package wsfn

import (
	"crypto/tls"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// Tests for wsfn/DR-0016: redirect_to_https on the http service makes it answer
// every request with a 308 to the https service, except the token files of an
// ACME challenge, which certbot --webroot fetches over http.

const acmeToken = "/.well-known/acme-challenge/LoqXcYV8q5ONbJQxbmR7SCTNo3tiAXDfowyjxAjEuX0"

// redirectAnswer runs the redirect in front of a handler that counts what
// reaches it, for a request with the given method, target and Host header.
func redirectAnswer(t *testing.T, https *Service, method, target, host string) (*httptest.ResponseRecorder, int32) {
	t.Helper()
	var reached int32
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&reached, 1)
		w.Write([]byte("next"))
	})
	req := httptest.NewRequest(method, target, nil)
	req.Host = host
	rec := httptest.NewRecorder()
	HTTPSRedirectRouter(https, next).ServeHTTP(rec, req)
	return rec, reached
}

// TestRedirectToHTTPSSendsA308ToTheConfiguredService checks the answer: 308 so
// that a POST stays a POST, the path and the query exactly as sent, and the
// host and port of the https service, not the Host header (which a client
// chooses). The port is left out when it is 443.
func TestRedirectToHTTPSSendsA308ToTheConfiguredService(t *testing.T) {
	tests := []struct {
		name, method, target, host string
		https                      *Service
		want                       string
	}{
		{"path and query", "GET", "/a/b?x=1&y=%20", "example.org", &Service{Scheme: "https", Host: "example.org", Port: "8443"}, "https://example.org:8443/a/b?x=1&y=%20"},
		{"encoded slash kept", "GET", "/a%2Fb", "example.org", &Service{Scheme: "https", Host: "example.org", Port: "8443"}, "https://example.org:8443/a%2Fb"},
		{"the root", "GET", "/", "example.org", &Service{Scheme: "https", Host: "example.org", Port: "8443"}, "https://example.org:8443/"},
		{"port 443 is left out", "GET", "/x", "example.org", &Service{Scheme: "https", Host: "example.org", Port: "443"}, "https://example.org/x"},
		{"a POST", "POST", "/form", "example.org", &Service{Scheme: "https", Host: "example.org", Port: "8443"}, "https://example.org:8443/form"},
		{"a HEAD", "HEAD", "/x", "example.org", &Service{Scheme: "https", Host: "example.org", Port: "8443"}, "https://example.org:8443/x"},
		{"the Host header does not steer it", "GET", "/x", "evil.example.com", &Service{Scheme: "https", Host: "example.org", Port: "8443"}, "https://example.org:8443/x"},
		{"no host is localhost", "GET", "/x", "anything", &Service{Scheme: "https", Port: "8443"}, "https://localhost:8443/x"},
		{"no port is 8443", "GET", "/x", "anything", &Service{Scheme: "https", Host: "example.org"}, "https://example.org:8443/x"},
		{"an IPv6 address", "GET", "/x", "anything", &Service{Scheme: "https", Host: "::1", Port: "8443"}, "https://[::1]:8443/x"},
	}
	for _, tt := range tests {
		rec, reached := redirectAnswer(t, tt.https, tt.method, tt.target, tt.host)
		if rec.Code != 308 {
			t.Errorf("%s: expected 308, got %d", tt.name, rec.Code)
		}
		if got := rec.Header().Get("Location"); got != tt.want {
			t.Errorf("%s: expected Location %q, got %q", tt.name, tt.want, got)
		}
		if reached != 0 {
			t.Errorf("%s: the request reached the service behind the redirect", tt.name)
		}
	}
}

// TestRedirectToHTTPSUsesTheHostHeaderOnlyForAWildcardHost checks the common
// set-up, an https service on 0.0.0.0 or ::, which has no address to send a
// browser to: the host of the request is used, with the https port, and only
// when it is a plain host name or address.
func TestRedirectToHTTPSUsesTheHostHeaderOnlyForAWildcardHost(t *testing.T) {
	for _, wildcard := range []string{"0.0.0.0", "::", "[::]"} {
		https := &Service{Scheme: "https", Host: wildcard, Port: "8443"}
		good := map[string]string{
			"site.example.org":      "https://site.example.org:8443/x",
			"site.example.org:8080": "https://site.example.org:8443/x", // the http port is dropped
			"192.0.2.10":            "https://192.0.2.10:8443/x",
			"192.0.2.10:8080":       "https://192.0.2.10:8443/x",
			"[2001:db8::1]":         "https://[2001:db8::1]:8443/x",
			"[2001:db8::1]:8080":    "https://[2001:db8::1]:8443/x",
			"localhost:8000":        "https://localhost:8443/x",
		}
		for host, want := range good {
			rec, _ := redirectAnswer(t, https, "GET", "/x", host)
			if rec.Code != 308 || rec.Header().Get("Location") != want {
				t.Errorf("%s, Host %q: expected 308 to %q, got %d %q", wildcard, host, want, rec.Code, rec.Header().Get("Location"))
			}
		}
		for _, host := range []string{"", "evil.com/x", "a b", "user@evil.com", "evil.com\\x", "evil.com?x", "evil.com#x", "-", "a..b", "[not-an-address]", "[2001:db8::1]8080", "[192.0.2.1]", "evil.com:80:80", "ev\til.com"} {
			rec, reached := redirectAnswer(t, https, "GET", "/x", host)
			if rec.Code != 400 || rec.Header().Get("Location") != "" || reached != 0 {
				t.Errorf("%s, Host %q: expected 400 and no redirect, got %d %q", wildcard, host, rec.Code, rec.Header().Get("Location"))
			}
		}
	}
}

// TestRedirectToHTTPSLeavesTheACMEChallengeAlone checks certbot --webroot still
// reaches its token file over http: only a token file directly in
// /.well-known/acme-challenge/ passes; anything else is redirected.
func TestRedirectToHTTPSLeavesTheACMEChallengeAlone(t *testing.T) {
	https := &Service{Scheme: "https", Host: "example.org", Port: "8443"}
	rec, reached := redirectAnswer(t, https, "GET", acmeToken, "example.org")
	if rec.Code != 200 || reached != 1 {
		t.Errorf("the token file must reach the service: got %d, reached %d", rec.Code, reached)
	}
	for _, target := range []string{
		"/.well-known/acme-challenge/",
		"/.well-known/acme-challenge/not.a.token",
		"/.well-known/acme-challenge/sub/LoqXcYV8q5ONbJQxbmR7SCTNo3tiAXDfowyjxAjEuX0",
		"/sub/.well-known/acme-challenge/LoqXcYV8q5ONbJQxbmR7SCTNo3tiAXDfowyjxAjEuX0",
		"/.well-known/acme-challenge/../secret",
		"/.well-known/secret.txt",
	} {
		rec, reached := redirectAnswer(t, https, "GET", target, "example.org")
		if rec.Code != 308 || reached != 0 {
			t.Errorf("%s: expected a redirect, got %d (reached %d)", target, rec.Code, reached)
		}
	}
}

// TestRedirectToHTTPSIsValidatedWhenAConfigurationLoads checks the setting
// belongs to the http service and needs an https one, in both formats: a
// redirect to a service that is not there would be a site that answers nothing.
func TestRedirectToHTTPSIsValidatedWhenAConfigurationLoads(t *testing.T) {
	dir := t.TempDir()
	cert, key, _ := makeCertificate(t)
	writePair(t, filepath.Join(dir, "c.pem"), filepath.Join(dir, "k.pem"), cert, key, time.Now())
	https := "[https]\nhost = \"example.org\"\nport = \"8443\"\ncert_pem = \"" + filepath.Join(dir, "c.pem") + "\"\nkey_pem = \"" + filepath.Join(dir, "k.pem") + "\"\n"
	tests := []struct {
		name, src string
		ok        bool
	}{
		{"both, as intended", "htdocs = \".\"\n[http]\nport = \"8000\"\nredirect_to_https = true\n" + https, true},
		{"false needs nothing", "htdocs = \".\"\n[http]\nport = \"8000\"\nredirect_to_https = false\n", true},
		{"no https service", "htdocs = \".\"\n[http]\nport = \"8000\"\nredirect_to_https = true\n", false},
		{"on the https service", "htdocs = \".\"\n[http]\nport = \"8000\"\n" + https + "redirect_to_https = true\n", false},
		{"on https alone", "htdocs = \".\"\n" + https + "redirect_to_https = true\n", false},
	}
	for _, tt := range tests {
		err := loadWS(writeConfig(t, "w.toml", tt.src))
		switch {
		case tt.ok && err != nil:
			t.Errorf("%s: expected it to load, got %v", tt.name, err)
		case !tt.ok && (err == nil || ExitCode(err) != 78 || !strings.Contains(err.Error(), "redirect_to_https")):
			t.Errorf("%s: expected a configuration error (78) naming redirect_to_https, got %v", tt.name, err)
		}
	}
	js := `{"htdocs": ".", "http": {"port": "8000", "redirect_to_https": true}}`
	if err := loadWS(writeConfig(t, "w.json", js)); err == nil || ExitCode(err) != 78 {
		t.Errorf("json, no https service: expected a configuration error (78), got %v", err)
	}
}

// TestRedirectToHTTPSIsKeptByDump checks the setting survives DumpWebService
// and a load, as the DR-0011 settings do: the dump copies field by field.
func TestRedirectToHTTPSIsKeptByDump(t *testing.T) {
	dir := t.TempDir()
	cert, key, _ := makeCertificate(t)
	writePair(t, filepath.Join(dir, "c.pem"), filepath.Join(dir, "k.pem"), cert, key, time.Now())
	for _, ext := range []string{"toml", "json"} {
		ws := &WebService{
			DocRoot: ".",
			Http:    &Service{Scheme: "http", Host: "localhost", Port: "8000", RedirectToHTTPS: true},
			Https:   &Service{Scheme: "https", Host: "localhost", Port: "8443", CertPEM: filepath.Join(dir, "c.pem"), KeyPEM: filepath.Join(dir, "k.pem")},
		}
		p := filepath.Join(t.TempDir(), "web."+ext)
		if err := ws.DumpWebService(p); err != nil {
			t.Fatalf("%s: %v", ext, err)
		}
		got, err := LoadWebService(p)
		if err != nil {
			t.Fatalf("%s: the dumped file does not load: %v", ext, err)
		}
		if got.Http == nil || !got.Http.RedirectToHTTPS {
			t.Errorf("%s: redirect_to_https was dropped", ext)
		}
	}
}

// TestRunRedirectsHTTPToHTTPS runs both services and follows the redirect: the
// http service answers 308 to the https one, which answers the page, a login is
// not asked for over http, and the ACME token file is still served over http.
func TestRunRedirectsHTTPToHTTPS(t *testing.T) {
	ports := make([]string, 2)
	for i := range ports {
		l, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Skip("cannot listen:", err)
		}
		_, ports[i], _ = net.SplitHostPort(l.Addr().String())
		l.Close()
	}
	dir := t.TempDir()
	cert, key, _ := makeCertificate(t)
	writePair(t, filepath.Join(dir, "c.pem"), filepath.Join(dir, "k.pem"), cert, key, time.Now())
	root := t.TempDir()
	os.WriteFile(filepath.Join(root, "index.html"), []byte("secure page"), 0o644)
	os.WriteFile(filepath.Join(root, "page.txt"), []byte("secure page"), 0o644)
	os.MkdirAll(filepath.Join(root, ".well-known", "acme-challenge"), 0o755)
	os.WriteFile(filepath.Join(root, filepath.FromSlash(acmeToken)), []byte("token.key"), 0o644)
	ws := &WebService{
		DocRoot: root,
		Access:  aliceAccess("/"),
		Http:    &Service{Scheme: "http", Host: "127.0.0.1", Port: ports[0], RedirectToHTTPS: true},
		Https:   &Service{Scheme: "https", Host: "127.0.0.1", Port: ports[1], CertPEM: filepath.Join(dir, "c.pem"), KeyPEM: filepath.Join(dir, "k.pem")},
	}
	go ws.Run()
	t.Cleanup(func() { ws.Shutdown(t.Context()) })
	httpBase, httpsBase := "http://127.0.0.1:"+ports[0], "https://127.0.0.1:"+ports[1]
	client := &http.Client{
		Timeout:       5 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		Transport:     &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}},
	}
	var resp *http.Response
	var err error
	for i := 0; i < 60; i++ {
		if resp, err = client.Get(httpBase + "/page.txt?x=1"); err == nil {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if err != nil {
		t.Fatal("the http service did not start:", err)
	}
	resp.Body.Close()
	if resp.StatusCode != 308 || resp.Header.Get("Location") != httpsBase+"/page.txt?x=1" {
		t.Fatalf("expected 308 to %s/page.txt?x=1, got %d %q (a login must not be asked for over http)", httpsBase, resp.StatusCode, resp.Header.Get("Location"))
	}
	// The https service answers; the whole site is behind a login there.
	req, _ := http.NewRequest("GET", resp.Header.Get("Location"), nil)
	req.SetBasicAuth("alice", "secret")
	for i := 0; i < 60; i++ {
		if resp, err = client.Do(req); err == nil {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if err != nil {
		t.Fatal("the https service did not start:", err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 200 || string(body) != "secure page" {
		t.Errorf("following the redirect: expected the page, got %d %q", resp.StatusCode, body)
	}
	// certbot --webroot reaches its token over http, whatever protects the site.
	if resp, err = client.Get(httpBase + acmeToken); err != nil {
		t.Fatal(err)
	}
	body, _ = io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode == 308 || resp.StatusCode == 301 {
		t.Errorf("the ACME token file was redirected: %d", resp.StatusCode)
	}
	_ = body
}
