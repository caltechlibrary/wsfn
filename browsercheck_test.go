//go:build browsercheck

package wsfn

// This test drives a real browser against real wsfn servers to check what a
// page on one origin can read from another. It is not part of "go test": it
// needs a browser, so it runs only with the browsercheck tag and
// BROWSER_CHECK set to a comma-separated list of browsers:
//
//	BROWSER_CHECK=chrome,firefox go test -tags browsercheck -run BrowserCORS -v .
//
// A page served from one origin (http://page.test.localhost:PORT) fetches from
// wsfn servers on other origins (http://127.0.0.1:PORT), each with a different
// CORS policy, and POSTs what the browser let it see back to this test. It
// works in any browser, headless or not, with no WebDriver.
//
// chrome and firefox run headless in a throwaway profile. safari has no
// headless mode: it opens a visible tab in the user's own Safari.

import (
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// scenario is one fetch the page makes.
type scenario struct {
	Name string                 `json:"name"`
	URL  string                 `json:"url"`
	Init map[string]interface{} `json:"init,omitempty"`
}

// observed is what the page saw.
type observed struct {
	Name            string   `json:"name"`
	Outcome         string   `json:"outcome"`
	Status          int      `json:"status"`
	ContentType     *string  `json:"contentType"`
	ContentLocation *string  `json:"contentLocation"`
	Vary            *string  `json:"vary"`
	Names           []string `json:"names"`
	Error           string   `json:"error"`
	Origin          string   `json:"origin"`
	UserAgent       string   `json:"ua"`
}

// pageHTML is the test page. __CONFIG__ is replaced with the scenarios.
const pageHTML = `<!doctype html><meta charset="utf-8"><title>wsfn CORS check</title>
<pre id="log">running</pre>
<script>
const cfg = __CONFIG__;
async function run(s) {
  const out = {name: s.name};
  try {
    const res = await fetch(s.url, s.init || {});
    out.outcome = "ok"; out.status = res.status;
    out.contentType = res.headers.get("Content-Type");
    out.contentLocation = res.headers.get("Content-Location");
    out.vary = res.headers.get("Vary");
    out.names = Array.from(res.headers.keys());
    await res.text();
  } catch (e) { out.outcome = "blocked"; out.error = String(e); }
  return out;
}
(async () => {
  const results = [];
  for (const s of cfg) { results.push(await run(s)); }
  results.push({name: "_page", origin: location.origin, ua: navigator.userAgent});
  document.getElementById("log").textContent = JSON.stringify(results, null, 1);
  await fetch("/report", {method: "POST", body: JSON.stringify(results)});
})();
</script>`

// browserCommand returns the command that opens url in a browser, with its
// throwaway profile in dir, or an error if the browser is not installed.
func browserCommand(name, url, dir string) (*exec.Cmd, error) {
	switch name {
	case "chrome":
		app := "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome"
		if _, err := os.Stat(app); err != nil {
			return nil, err
		}
		return exec.Command(app, "--headless=new", "--disable-gpu", "--no-first-run", "--no-default-browser-check",
			"--disable-extensions", "--user-data-dir="+dir, url), nil
	case "firefox":
		app := "/Applications/Firefox.app/Contents/MacOS/firefox"
		if _, err := os.Stat(app); err != nil {
			return nil, err
		}
		return exec.Command(app, "-headless", "-no-remote", "-profile", dir, url), nil
	case "safari":
		return exec.Command("open", "-a", "Safari", url), nil
	}
	return nil, fmt.Errorf("unknown browser %q", name)
}

// TestBrowserCORS runs the scenarios in each browser named in BROWSER_CHECK.
func TestBrowserCORS(t *testing.T) {
	browsers := os.Getenv("BROWSER_CHECK")
	if browsers == "" {
		t.Skip("set BROWSER_CHECK=chrome,firefox,safari to run")
	}
	for _, name := range strings.Split(browsers, ",") {
		name = strings.TrimSpace(name)
		t.Run(name, func(t *testing.T) { browserCORS(t, name) })
	}
}

// browserCORS runs the scenarios in one browser.
func browserCORS(t *testing.T, browser string) {
	root := t.TempDir()
	for name, body := range map[string]string{
		"index.html": "<h1>html</h1>", "index.md": "# md", "a.txt": "a", "private/x.txt": "p",
	} {
		p := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	// The page server. Its port decides the page origin, which the policies name.
	pageListener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Skip("cannot listen:", err)
	}
	_, pagePort, _ := net.SplitHostPort(pageListener.Addr().String())
	pageOrigin := "http://page.test.localhost:" + pagePort

	server := func(policy *CORSPolicy) string {
		return runServer(t, &WebService{DocRoot: root, CORS: policy})
	}
	login := &Access{AuthType: "basic", Encryption: "argon2id", AuthName: "test", Routes: []string{"/private/"}}
	if !login.UpdateAccess("alice", "secret") {
		t.Fatal("could not add a user")
	}
	protected := runServer(t, &WebService{DocRoot: root, Access: login, CORS: &CORSPolicy{Origins: []string{pageOrigin}, Headers: []string{"Authorization"}}})

	// A control that is not wsfn: it sends Content-Location with CORS but does
	// not expose it, which is what shows the browser really does hide it.
	control := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Content-Location", "/index.md")
		w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
		fmt.Fprint(w, "# md")
	}))
	t.Cleanup(control.Close)

	markdown := map[string]interface{}{"headers": map[string]string{"Accept": "text/markdown, text/x-opml"}}
	authorized := map[string]interface{}{"headers": map[string]string{"Authorization": "Bearer x"}}
	credentials := map[string]interface{}{"credentials": "include"}
	scenarios := []scenario{
		{"A default policy, Markdown fetch", server(nil) + "/", markdown},
		{"B other headers exposed, Markdown fetch", server(&CORSPolicy{Origins: []string{"*"}, ExposedHeaders: []string{"X-Other"}}) + "/", markdown},
		{"Z control: a server that does not expose it", control.URL + "/", markdown},
		{"C named origin", server(&CORSPolicy{Origins: []string{pageOrigin}}) + "/a.txt", nil},
		{"D wildcard host matches", server(&CORSPolicy{Origins: []string{"http://*.test.localhost:" + pagePort}}) + "/a.txt", nil},
		{"E wildcard host of another domain", server(&CORSPolicy{Origins: []string{"http://*.other.localhost:" + pagePort}}) + "/a.txt", nil},
		{"F same host, another port", server(&CORSPolicy{Origins: []string{"http://page.test.localhost:1"}}) + "/a.txt", nil},
		{"G preflight, Authorization allowed", server(&CORSPolicy{Origins: []string{pageOrigin}, Headers: []string{"Authorization", "Content-Type"}, MaxAge: 60}) + "/a.txt", authorized},
		{"H preflight, Authorization not allowed", server(&CORSPolicy{Origins: []string{pageOrigin}, Headers: []string{"Content-Type"}}) + "/a.txt", authorized},
		{"I credentials, named origin", server(&CORSPolicy{Origins: []string{pageOrigin}, AllowCredentials: true}) + "/a.txt", credentials},
		{"J credentials, default policy (*)", server(nil) + "/a.txt", credentials},
		{"K 401 readable", protected + "/private/x.txt", nil},
		{"L preflight and login", protected + "/private/x.txt", map[string]interface{}{"headers": map[string]string{"Authorization": "Basic YWxpY2U6c2VjcmV0"}}},
	}
	config, _ := json.Marshal(scenarios)

	done := make(chan []observed, 1)
	mux := http.NewServeMux()
	mux.HandleFunc("/page.html", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprint(w, strings.Replace(pageHTML, "__CONFIG__", string(config), 1))
	})
	mux.HandleFunc("/report", func(w http.ResponseWriter, r *http.Request) {
		var results []observed
		if err := json.NewDecoder(r.Body).Decode(&results); err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		select {
		case done <- results:
		default:
		}
	})
	srv := &http.Server{Handler: mux}
	go srv.Serve(pageListener)
	// macOS resolves *.localhost to ::1 for the system resolver (Safari), so
	// listen there too, on the same port, when IPv6 loopback is available.
	if v6, err := net.Listen("tcp", "[::1]:"+pagePort); err == nil {
		go srv.Serve(v6)
	}
	defer srv.Close()

	cmd, err := browserCommand(browser, pageOrigin+"/page.html", t.TempDir())
	if err != nil {
		t.Skipf("%s is not available: %v", browser, err)
	}
	if err := cmd.Start(); err != nil {
		t.Skipf("cannot start %s: %v", browser, err)
	}
	if browser != "safari" {
		defer func() { cmd.Process.Kill(); cmd.Wait() }()
	}

	var results []observed
	select {
	case results = <-done:
	case <-time.After(60 * time.Second):
		t.Fatalf("%s did not report in 60 seconds; did it resolve %s?", browser, pageOrigin)
	}

	byName := map[string]observed{}
	for _, r := range results {
		byName[r.Name] = r
		if r.Name == "_page" {
			t.Logf("%s: page origin %s, %s", browser, r.Origin, r.UserAgent)
		}
	}
	str := func(p *string) string {
		if p == nil {
			return "<none>"
		}
		return *p
	}
	for _, s := range scenarios {
		r := byName[s.Name]
		t.Logf("%-42s %-8s status=%d content-type=%s content-location=%s", s.Name, r.Outcome, r.Status, str(r.ContentType), str(r.ContentLocation))
	}

	expectOK := func(name string, status int) {
		r := byName[name]
		if r.Outcome != "ok" || (status != 0 && r.Status != status) {
			t.Errorf("%s: expected the page to read the response (status %d), got %s status=%d %s", name, status, r.Outcome, r.Status, r.Error)
		}
	}
	expectBlocked := func(name string) {
		if r := byName[name]; r.Outcome != "blocked" {
			t.Errorf("%s: expected the browser to block it, got %s status=%d", name, r.Outcome, r.Status)
		}
	}

	// What the specification says, checked in the browser.
	expectOK("A default policy, Markdown fetch", 200)
	if r := byName["A default policy, Markdown fetch"]; r.ContentType == nil || !strings.HasPrefix(*r.ContentType, "text/markdown") {
		t.Errorf("A: expected the Markdown version, got content-type %s", str(r.ContentType))
	}
	// wsfn exposes Content-Location by default, and still does when other
	// headers are listed.
	for _, name := range []string{"A default policy, Markdown fetch", "B other headers exposed, Markdown fetch"} {
		if r := byName[name]; r.ContentLocation == nil || *r.ContentLocation != "/index.md" {
			t.Errorf("%s: expected the page to see Content-Location /index.md, got %s", name, str(r.ContentLocation))
		}
	}
	expectOK("B other headers exposed, Markdown fetch", 200)
	// The control: Content-Location is not CORS-safelisted, so a cross-origin
	// page does not see it unless the server exposes it. If this fails the
	// browser has changed, and so has the reason wsfn exposes the header.
	expectOK("Z control: a server that does not expose it", 200)
	if r := byName["Z control: a server that does not expose it"]; r.ContentLocation != nil {
		t.Errorf("Z: a page should not see an unexposed Content-Location, but saw %q", *r.ContentLocation)
	}
	expectOK("C named origin", 200)
	expectOK("D wildcard host matches", 200)
	expectBlocked("E wildcard host of another domain")
	expectBlocked("F same host, another port")
	expectOK("G preflight, Authorization allowed", 200)
	expectBlocked("H preflight, Authorization not allowed")
	expectOK("I credentials, named origin", 200)
	expectBlocked("J credentials, default policy (*)")
	expectOK("K 401 readable", 401)
	expectOK("L preflight and login", 200)
}
