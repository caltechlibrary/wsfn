package wsfn

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestRedirectRoutesAreValidated checks a redirect that cannot work is refused
// when it is added: a target and a destination are paths on this service, in
// ASCII (the destination goes into a Location header), and no two targets
// overlap.
func TestRedirectRoutesAreValidated(t *testing.T) {
	good := map[string]string{"/old/": "/new/", "/a.html": "/b.html", "/x/": "/y/z/"}
	if _, err := MakeRedirectService(good); err != nil {
		t.Errorf("expected valid redirects to load, got %v", err)
	}
	bad := []struct {
		name   string
		routes map[string]string
	}{
		{"target without a slash", map[string]string{"old": "/new/"}},
		{"destination without a slash", map[string]string{"/old/": "new/"}},
		{"destination is a host", map[string]string{"/old/": "//evil.example/"}},
		{"destination is a URL", map[string]string{"/old/": "https://example.org/"}},
		{"empty destination", map[string]string{"/old/": ""}},
		{"non-ASCII destination", map[string]string{"/old/": "/café/"}},
		{"non-ASCII target", map[string]string{"/café/": "/new/"}},
		{"targets overlap", map[string]string{"/a/": "/x/", "/a/b/": "/y/"}},
		{"control character", map[string]string{"/old/": "/new/\r\nX: 1"}},
	}
	for _, tt := range bad {
		_, err := MakeRedirectService(tt.routes)
		if err == nil {
			t.Errorf("%s: expected an error", tt.name)
			continue
		}
		if ExitCode(err) != 78 {
			t.Errorf("%s: expected a configuration error (78), got %d (%v)", tt.name, ExitCode(err), err)
		}
	}
}

// TestRedirectRouter checks what a redirect sends: 301, the destination with
// the rest of the path, the query kept, a trailing slash kept, and a Location
// that is ASCII.
func TestRedirectRouter(t *testing.T) {
	svc, err := MakeRedirectService(map[string]string{"/old/": "/new/", "/a.html": "/b.html"})
	if err != nil {
		t.Fatal(err)
	}
	reached := false
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { reached = true; w.WriteHeader(404) })
	h := svc.RedirectRouter(next)
	tests := []struct{ target, location string }{
		{"/old/page", "/new/page"},
		{"/old/page?x=1&y=a%20b", "/new/page?x=1&y=a%20b"},
		{"/old/", "/new/"},
		{"/old/dir/", "/new/dir/"},
		{"/old/caf%C3%A9", "/new/caf%C3%A9"},
		{"/old/a%20b", "/new/a%20b"},
		{"/a.html", "/b.html"},
		{"/old/../../x", "/x"},
	}
	for _, tt := range tests {
		reached = false
		rec := do(h, "GET", tt.target, nil)
		if rec.Code != 301 || rec.Header().Get("Location") != tt.location || reached {
			t.Errorf("%s: expected 301 to %q, got %d %q (handler reached: %t)", tt.target, tt.location, rec.Code, rec.Header().Get("Location"), reached)
		}
		if !isASCII(rec.Header().Get("Location")) {
			t.Errorf("%s: Location %q is not ASCII", tt.target, rec.Header().Get("Location"))
		}
	}
	for _, target := range []string{"/elsewhere", "/old", "/new/page", "/"} {
		reached = false
		do(h, "GET", target, nil)
		if !reached {
			t.Errorf("%s: expected a path with no redirect to reach the handler", target)
		}
	}
}

// TestLoadRedirects checks the CSV file: comments, paths without a leading
// slash, and a row with one field is an error that names the line. A third
// column is a status and more are notes (wsfn/DR-0017, redirect_status_test.go).
func TestLoadRedirects(t *testing.T) {
	dir := t.TempDir()
	ok := writeTemp(t, dir, "ok.csv", "# comment\n/old/,/new/\nelsewhere/,/there/\n\"/a.html\",\"/b.html\"\n")
	m, err := LoadRedirects(ok)
	if err != nil || len(m) != 3 || m["/old/"] != "/new/" || m["/elsewhere/"] != "/there/" || m["/a.html"] != "/b.html" {
		t.Errorf("expected three redirects, got %v (%v)", m, err)
	}
	for name, body := range map[string]string{
		"one field":       "/old/\n",
		"a bad row among": "/a/,/b/\n/c/\n",
		"bad quoting":     "\"/old/,/new/\n",
	} {
		p := writeTemp(t, dir, "bad.csv", body)
		_, err := LoadRedirects(p)
		if err == nil || ExitCode(err) != 78 || !strings.Contains(err.Error(), "bad.csv") {
			t.Errorf("%s: expected a configuration error naming the file, got %v", name, err)
		}
	}
	if _, err := LoadRedirects(filepath.Join(dir, "absent.csv")); err == nil || ExitCode(err) != 66 {
		t.Errorf("expected a missing file to be 66, got %v", err)
	}
}

// TestRedirectsLoadWithConfiguration checks redirects in a web service
// configuration, in the file and in a CSV file, are checked when it loads.
func TestRedirectsLoadWithConfiguration(t *testing.T) {
	dir := t.TempDir()
	csv := writeTemp(t, dir, "r.csv", "/a/,/b/\n")
	ok := writeTemp(t, dir, "ok.toml", "htdocs = \""+dir+"\"\nredirects_csv = \""+csv+"\"\n[redirects]\n\"/old/\" = \"/new/\"\n")
	if _, err := LoadWebService(ok); err != nil {
		t.Errorf("expected valid redirects to load, got %v", err)
	}
	collide := writeTemp(t, dir, "collide.toml", "htdocs = \""+dir+"\"\nredirects_csv = \""+csv+"\"\n[redirects]\n\"/a/b/\" = \"/new/\"\n")
	missing := writeTemp(t, dir, "missing.toml", "htdocs = \""+dir+"\"\nredirects_csv = \""+filepath.Join(dir, "absent.csv")+"\"\n")
	hostile := writeTemp(t, dir, "hostile.toml", "htdocs = \""+dir+"\"\n[redirects]\n\"/old/\" = \"//evil.example/\"\n")
	for name, p := range map[string]string{"overlap between the file and the CSV": collide, "destination is a host": hostile} {
		if _, err := LoadWebService(p); err == nil || ExitCode(err) != 78 || !strings.Contains(err.Error(), filepath.Base(p)) {
			t.Errorf("%s: expected a configuration error naming the file, got %v", name, err)
		}
	}
	if _, err := LoadWebService(missing); err == nil || ExitCode(err) != 66 {
		t.Errorf("expected a missing redirects file to be 66, got %v", err)
	}
}

// noFollow is a client that returns a redirect instead of following it.
var noFollow = &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

// TestRunAppliesRedirects checks the running server redirects what the
// configuration says, from the file and from a CSV file. It once loaded them
// and did nothing.
func TestRunAppliesRedirects(t *testing.T) {
	root := t.TempDir()
	os.WriteFile(filepath.Join(root, "index.html"), []byte("home"), 0o644)
	os.MkdirAll(filepath.Join(root, "new"), 0o755)
	os.WriteFile(filepath.Join(root, "new", "page.html"), []byte("page"), 0o644)
	csv := writeTemp(t, t.TempDir(), "r.csv", "/csv/,/new/\n")
	base := runServer(t, &WebService{DocRoot: root, Redirects: map[string]string{"/old/": "/new/"}, RedirectsCSV: csv})
	for target, want := range map[string]string{"/old/page.html": "/new/page.html", "/csv/page.html": "/new/page.html", "/old/": "/new/"} {
		resp, err := noFollow.Get(base + target)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != 301 || resp.Header.Get("Location") != want {
			t.Errorf("%s: expected 301 to %s, got %d %q", target, want, resp.StatusCode, resp.Header.Get("Location"))
		}
	}
	resp, err := noFollow.Get(base + "/new/page.html")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Errorf("expected a path with no redirect to be served, got %d", resp.StatusCode)
	}
}

// TestRunRefusesBadRedirects checks Run will not start with redirects that
// cannot work, for a service built in code.
func TestRunRefusesBadRedirects(t *testing.T) {
	ws := &WebService{DocRoot: t.TempDir(), Http: &Service{Scheme: "http", Host: "127.0.0.1", Port: "0"}, Redirects: map[string]string{"/old/": "//evil.example/"}}
	if got := runOrTimeout(t, ws); got != 78 {
		t.Errorf("expected 78, got %d", got)
	}
}

// runOrTimeout runs ws and returns the exit code of the error Run returned.
// Run returns at once when it refuses to start; if it starts serving it never
// returns, so it is given two seconds, and a test that expected a refusal
// fails with -1 instead of hanging.
func runOrTimeout(t *testing.T, ws *WebService) int {
	t.Helper()
	done := make(chan error, 1)
	go func() { done <- ws.Run() }()
	select {
	case err := <-done:
		return ExitCode(err)
	case <-time.After(2 * time.Second):
		t.Errorf("expected Run to refuse to start, but it started serving")
		return -1
	}
}
