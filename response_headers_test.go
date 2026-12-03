package wsfn

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// backendSeeing returns a backend that records the headers of the last
// request it got and answers 200.
func backendSeeing(t *testing.T) (*httptest.Server, *http.Header) {
	t.Helper()
	seen := &http.Header{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*seen = r.Header.Clone()
		w.Write([]byte("backend"))
	}))
	t.Cleanup(srv.Close)
	return srv, seen
}

func proxyRoute(t *testing.T, prefix, url string) *ReverseProxyService {
	t.Helper()
	rps := NewReverseProxyService()
	if err := rps.AddReverseProxyRoute(prefix, url); err != nil {
		t.Fatal(err)
	}
	return rps
}

func aliceAccess(routes ...string) *Access {
	a := &Access{AuthType: "basic", Encryption: "argon2id", AuthName: "test", Routes: routes}
	a.UpdateAccess("alice", "secret")
	return a
}

func get(t *testing.T, url string, header map[string]string, user, pass string) (*http.Response, string) {
	t.Helper()
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		t.Fatal(err)
	}
	for k, v := range header {
		req.Header.Set(k, v)
	}
	if user != "" {
		req.SetBasicAuth(user, pass)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	buf := make([]byte, 4096)
	n, _ := resp.Body.Read(buf)
	return resp, string(buf[:n])
}

// TestRemoteUserHeaderIsSetFromTheLogin checks a proxied backend is told who
// logged in, in the header the configuration names (Apache plus Shibboleth set
// X-Remote-User from REMOTE_USER the same way).
func TestRemoteUserHeaderIsSetFromTheLogin(t *testing.T) {
	backend, seen := backendSeeing(t)
	base := runServer(t, &WebService{
		DocRoot:          t.TempDir(),
		Access:           aliceAccess("/tms/"),
		ReverseProxy:     proxyRoute(t, "/tms/", backend.URL+"/"),
		RemoteUserHeader: "X-Remote-User",
	})
	resp, body := get(t, base+"/tms/x", nil, "alice", "secret")
	if resp.StatusCode != 200 || body != "backend" {
		t.Fatalf("expected the backend's answer, got %d %q", resp.StatusCode, body)
	}
	if got := seen.Get("X-Remote-User"); got != "alice" {
		t.Errorf("expected X-Remote-User alice, got %q", got)
	}
}

// TestRemoteUserHeaderCannotBeForged checks a client's own copy of the header
// never reaches the backend: not when someone else is logged in, not on a path
// with no login, and not when the header differs only in case.
func TestRemoteUserHeaderCannotBeForged(t *testing.T) {
	backend, seen := backendSeeing(t)
	base := runServer(t, &WebService{
		DocRoot:          t.TempDir(),
		Access:           aliceAccess("/tms/"),
		ReverseProxy:     proxyRoute(t, "/tms/", backend.URL+"/"),
		RemoteUserHeader: "X-Remote-User",
	})
	// Logged in as alice, claims to be admin.
	get(t, base+"/tms/x", map[string]string{"X-Remote-User": "admin"}, "alice", "secret")
	if got := seen.Get("X-Remote-User"); got != "alice" {
		t.Errorf("a forged header won over the login: got %q", got)
	}
	// WSGI and CGI backends (DIBS is Python) turn X_Remote_User and X-Remote-User
	// into the same variable, so the underscore spelling is removed too.
	get(t, base+"/tms/x", map[string]string{"X_Remote_User": "admin"}, "alice", "secret")
	if got := seen.Get("X_Remote_User"); got != "" {
		t.Errorf("an underscore spelling of the header reached the backend: %q", got)
	}
	// A proxied path nobody logs in to: the header is removed, not passed on.
	base2 := runServer(t, &WebService{
		DocRoot:          t.TempDir(),
		ReverseProxy:     proxyRoute(t, "/open/", backend.URL+"/"),
		RemoteUserHeader: "X-Remote-User",
	})
	get(t, base2+"/open/x", map[string]string{"x-remote-user": "admin"}, "", "")
	if got := seen.Get("X-Remote-User"); got != "" {
		t.Errorf("a forged header reached the backend with no login: %q", got)
	}
}

// TestRemoteUserHeaderIsOffByDefault checks nothing is added or removed when
// the setting is empty: a site behind another front end that already sets the
// header keeps working.
func TestRemoteUserHeaderIsOffByDefault(t *testing.T) {
	backend, seen := backendSeeing(t)
	base := runServer(t, &WebService{
		DocRoot:      t.TempDir(),
		Access:       aliceAccess("/tms/"),
		ReverseProxy: proxyRoute(t, "/tms/", backend.URL+"/"),
	})
	get(t, base+"/tms/x", map[string]string{"X-Remote-User": "front-end"}, "alice", "secret")
	if got := seen.Get("X-Remote-User"); got != "front-end" {
		t.Errorf("expected the front end's header to pass untouched, got %q", got)
	}
}

// TestRemoteUserHeaderIsValidated checks a name that cannot be a header is a
// configuration error (78) when the service starts.
func TestRemoteUserHeaderIsValidated(t *testing.T) {
	for _, name := range []string{"X Remote", "X-Remote\r\nX-Injected: 1", "X-Rémote", "Authorization", "Host"} {
		ws := &WebService{DocRoot: t.TempDir(), Http: &Service{Scheme: "http", Host: "127.0.0.1", Port: "0"}, RemoteUserHeader: name}
		if got := runOrTimeout(t, ws); got != 78 {
			t.Errorf("%q: expected 78, got %d", name, got)
		}
	}
}

// TestResponseHeadersByPrefix checks the headers reach files, a proxied
// backend and an error, a longer prefix wins for the same header, and a path
// outside every prefix gets none.
func TestResponseHeadersByPrefix(t *testing.T) {
	backend, _ := backendSeeing(t)
	root := t.TempDir()
	os.MkdirAll(filepath.Join(root, "docs"), 0o755)
	os.WriteFile(filepath.Join(root, "docs", "a.txt"), []byte("a"), 0o644)
	os.WriteFile(filepath.Join(root, "b.txt"), []byte("b"), 0o644)
	base := runServer(t, &WebService{
		DocRoot:      root,
		ReverseProxy: proxyRoute(t, "/tms/", backend.URL+"/"),
		ResponseHeaders: map[string]map[string]string{
			"/":      {"Referrer-Policy": "same-origin"},
			"/tms/":  {"Cache-Control": "no-cache, must-revalidate"},
			"/docs/": {"Cache-Control": "max-age=60"},
		},
	})
	tests := []struct{ path, header, want string }{
		{"/tms/x", "Cache-Control", "no-cache, must-revalidate"}, // proxied
		{"/docs/a.txt", "Cache-Control", "max-age=60"},           // a file
		{"/docs/missing", "Cache-Control", "max-age=60"},         // a 404
		{"/b.txt", "Cache-Control", ""},                          // outside the prefixes
		{"/b.txt", "Referrer-Policy", "same-origin"},             // "/" covers everything
		{"/tms/x", "Referrer-Policy", "same-origin"},             // and stacks with a longer one
	}
	for _, tt := range tests {
		resp, _ := get(t, base+tt.path, nil, "", "")
		if got := resp.Header.Get(tt.header); got != tt.want {
			t.Errorf("%s %s: expected %q, got %q", tt.path, tt.header, tt.want, got)
		}
	}
}

// TestResponseHeadersLoadWithConfiguration checks the table loads from TOML
// and JSON.
func TestResponseHeadersLoadWithConfiguration(t *testing.T) {
	dir := t.TempDir()
	toml := filepath.Join(dir, "w.toml")
	os.WriteFile(toml, []byte("htdocs = \".\"\nremote_user_header = \"X-Remote-User\"\n[response_headers.\"/tms/\"]\n\"Cache-Control\" = \"no-cache\"\n"), 0o600)
	ws, err := LoadWebService(toml)
	if err != nil {
		t.Fatal(err)
	}
	if ws.ResponseHeaders["/tms/"]["Cache-Control"] != "no-cache" || ws.RemoteUserHeader != "X-Remote-User" {
		t.Errorf("TOML did not load: %+v %q", ws.ResponseHeaders, ws.RemoteUserHeader)
	}
	js := filepath.Join(dir, "w.json")
	os.WriteFile(js, []byte(`{"htdocs":".","response_headers":{"/tms/":{"Cache-Control":"no-cache"}}}`), 0o600)
	ws, err = LoadWebService(js)
	if err != nil {
		t.Fatal(err)
	}
	if ws.ResponseHeaders["/tms/"]["Cache-Control"] != "no-cache" {
		t.Errorf("JSON did not load: %+v", ws.ResponseHeaders)
	}
}

// TestResponseHeadersAreValidated checks a header that cannot be sent is a
// configuration error (78) at start: the name is a token, the value printable
// ASCII (no line break), and the prefix starts with a slash.
func TestResponseHeadersAreValidated(t *testing.T) {
	bad := []map[string]map[string]string{
		{"/": {"X Bad": "v"}},
		{"/": {"X-Bad": "v\r\nX-Injected: 1"}},
		{"/": {"X-Bad": "café"}},
		{"/": {"": "v"}},
		{"tms": {"X-Ok": "v"}}, // no leading slash
		{"/": {"Content-Length": "0"}},
		{"/": {"Content-Encoding": "gzip"}},
		{"/": {"Set-Cookie": "a=b"}},
	}
	for _, m := range bad {
		ws := &WebService{DocRoot: t.TempDir(), Http: &Service{Scheme: "http", Host: "127.0.0.1", Port: "0"}, ResponseHeaders: m}
		if got := runOrTimeout(t, ws); got != 78 {
			t.Errorf("%v: expected 78, got %d", m, got)
		}
	}
}

// TestRemoteUserHeaderIgnoresUnverifiedCredentials checks credentials sent to
// a path that needs no login do not set the header: they were never checked,
// so "alice" with any password would otherwise become the remote user.
func TestRemoteUserHeaderIgnoresUnverifiedCredentials(t *testing.T) {
	backend, seen := backendSeeing(t)
	rps := proxyRoute(t, "/open/", backend.URL+"/")
	base := runServer(t, &WebService{
		DocRoot:          t.TempDir(),
		Access:           aliceAccess("/tms/"),
		ReverseProxy:     rps,
		RemoteUserHeader: "X-Remote-User",
	})
	get(t, base+"/open/x", nil, "alice", "not-the-password")
	if got := seen.Get("X-Remote-User"); got != "" {
		t.Errorf("unverified credentials set the remote user: %q", got)
	}
}

// TestResponseHeadersReplaceTheBackendsOwn checks a configured header replaces
// the value a proxied backend sent (Apache's Header always set), so the client
// does not get two Cache-Control headers.
func TestResponseHeadersReplaceTheBackendsOwn(t *testing.T) {
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "max-age=999")
		w.Write([]byte("backend"))
	}))
	t.Cleanup(backend.Close)
	base := runServer(t, &WebService{
		DocRoot:         t.TempDir(),
		ReverseProxy:    proxyRoute(t, "/tms/", backend.URL+"/"),
		ResponseHeaders: map[string]map[string]string{"/tms/": {"Cache-Control": "no-cache, must-revalidate"}},
	})
	resp, _ := get(t, base+"/tms/x", nil, "", "")
	if got := resp.Header.Values("Cache-Control"); len(got) != 1 || got[0] != "no-cache, must-revalidate" {
		t.Errorf("expected the configured Cache-Control alone, got %q", got)
	}
}

// TestResponseHeadersLongerPrefixWins checks that when two prefixes set the
// same header for a path the longer one wins, in any letter case of the name,
// and that the shorter one still applies outside it.
func TestResponseHeadersLongerPrefixWins(t *testing.T) {
	root := t.TempDir()
	os.MkdirAll(filepath.Join(root, "docs", "deep"), 0o755)
	for _, p := range []string{"b.txt", "docs/a.txt", "docs/deep/c.txt"} {
		os.WriteFile(filepath.Join(root, filepath.FromSlash(p)), []byte("x"), 0o644)
	}
	base := runServer(t, &WebService{
		DocRoot: root,
		ResponseHeaders: map[string]map[string]string{
			"/":           {"Cache-Control": "no-store"},
			"/docs/":      {"cache-control": "max-age=60"},
			"/docs/deep/": {"Cache-Control": "max-age=5"},
		},
	})
	for path, want := range map[string]string{
		"/b.txt":           "no-store",
		"/docs/a.txt":      "max-age=60",
		"/docs/deep/c.txt": "max-age=5",
	} {
		resp, _ := get(t, base+path, nil, "", "")
		if got := resp.Header.Values("Cache-Control"); len(got) != 1 || got[0] != want {
			t.Errorf("%s: expected %q alone, got %q", path, want, got)
		}
	}
}

// TestHeaderSettingsAreRefusedWhenTheFileLoads checks a bad response_headers or
// remote_user_header is exit 78 when the configuration file loads, as a bad
// content type is, and not only when the server starts: the help says so.
func TestHeaderSettingsAreRefusedWhenTheFileLoads(t *testing.T) {
	dir := t.TempDir()
	for name, src := range map[string]string{
		"bad header name":  "htdocs = \".\"\n[response_headers.\"/\"]\n\"X Bad\" = \"v\"\n",
		"no leading slash": "htdocs = \".\"\n[response_headers.\"tms\"]\n\"X-Ok\" = \"v\"\n",
		"set-cookie":       "htdocs = \".\"\n[response_headers.\"/\"]\n\"Set-Cookie\" = \"a=b\"\n",
		"non-ASCII value":  "htdocs = \".\"\n[response_headers.\"/\"]\n\"X-Ok\" = \"café\"\n",
		"bad remote user":  "htdocs = \".\"\nremote_user_header = \"X Remote\"\n",
		"authorization":    "htdocs = \".\"\nremote_user_header = \"Authorization\"\n",
	} {
		p := filepath.Join(dir, strings.ReplaceAll(name, " ", "_")+".toml")
		os.WriteFile(p, []byte(src), 0o600)
		if _, err := LoadWebService(p); err == nil || ExitCode(err) != 78 {
			t.Errorf("%s: expected a configuration error (78) at load, got %v", name, err)
		}
	}
}

// TestNoStoreOnRefusalWinsOverConfiguredCacheControl pins wsfn/DR-0013: the
// no-store that wsfn sends with a 401 or a 403 is never replaced by a
// configured Cache-Control, so a refusal is never stored by a cache. The
// configured value still applies to the answers that are not a refusal, and a
// prefix that sets none leaves no-store alone.
func TestNoStoreOnRefusalWinsOverConfiguredCacheControl(t *testing.T) {
	root := t.TempDir()
	os.MkdirAll(filepath.Join(root, "a"), 0o755)
	os.WriteFile(filepath.Join(root, "a", "x.txt"), []byte("x"), 0o644)
	base := runServer(t, &WebService{
		DocRoot:         root,
		Access:          usersAccess([]string{"/a/", "/b/"}, map[string][]string{"/a/": {"alice"}}, "alice", "bob"),
		ResponseHeaders: map[string]map[string]string{"/a/": {"Cache-Control": "no-cache"}},
	})
	tests := []struct {
		name, path, user, pass string
		status                 int
		cacheControl           string
	}{
		{"401 under a configured prefix", "/a/x.txt", "", "", 401, "no-store"},
		{"403 under a configured prefix", "/a/x.txt", "bob", "secret", 403, "no-store"},
		{"200 under a configured prefix", "/a/x.txt", "alice", "secret", 200, "no-cache"},
		{"401 under an unconfigured prefix", "/b/x", "", "", 401, "no-store"},
	}
	for _, tt := range tests {
		resp, _ := get(t, base+tt.path, nil, tt.user, tt.pass)
		if resp.StatusCode != tt.status || resp.Header.Get("Cache-Control") != tt.cacheControl {
			t.Errorf("%s: expected %d with Cache-Control %q, got %d %q", tt.name, tt.status, tt.cacheControl, resp.StatusCode, resp.Header.Get("Cache-Control"))
		}
	}
}
