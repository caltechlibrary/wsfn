package wsfn

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

// These tests are the embedding API for a program such as datasetd: mounted
// handlers, no static content, and CORS per mount (see the project note
// 20261201-embedding-and-extensibility.md, gaps 1 to 3).

func apiHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"path":%q}`, r.URL.Path)
	})
}

// TestMountedHandlerIsReached checks a handler mounted at a prefix gets the
// requests under it, with the path as the client sent it, and static files
// are still served for everything else.
func TestMountedHandlerIsReached(t *testing.T) {
	root := t.TempDir()
	os.WriteFile(filepath.Join(root, "a.txt"), []byte("file"), 0o644)
	base := runServer(t, &WebService{
		DocRoot: root,
		Mounts:  map[string]Mount{"/api/": {Handler: apiHandler()}},
	})
	resp, body := get(t, base+"/api/c/read", nil, "", "")
	if resp.StatusCode != 200 || body != `{"path":"/api/c/read"}` {
		t.Errorf("expected the mounted handler, got %d %q", resp.StatusCode, body)
	}
	if _, body := get(t, base+"/a.txt", nil, "", ""); body != "file" {
		t.Errorf("expected the static file, got %q", body)
	}
}

// TestMountedHandlerIsBehindAccessControl checks a mount is protected like any
// other path: a login is asked for, and the handler is not reached without it.
func TestMountedHandlerIsBehindAccessControl(t *testing.T) {
	reached := false
	base := runServer(t, &WebService{
		DocRoot: t.TempDir(),
		Access:  aliceAccess("/api/"),
		Mounts: map[string]Mount{"/api/": {Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			reached = true
		})}},
	})
	if resp, _ := get(t, base+"/api/x", nil, "", ""); resp.StatusCode != 401 || reached {
		t.Errorf("expected 401 and the handler not reached, got %d reached=%v", resp.StatusCode, reached)
	}
	if resp, _ := get(t, base+"/api/x", nil, "alice", "secret"); resp.StatusCode != 200 || !reached {
		t.Errorf("expected 200 after a login, got %d reached=%v", resp.StatusCode, reached)
	}
	// The dirty path does not skip the login either.
	reached = false
	if resp, _ := get(t, base+"/x/../api/x", nil, "", ""); resp.StatusCode == 200 || reached {
		t.Errorf("a dirty path reached the mount without a login (%d)", resp.StatusCode)
	}
}

// TestMountedHandlerBeatsStaticFiles checks a mount wins over a file of the
// same path, and the dot-path guard still applies to files only.
func TestMountedHandlerBeatsStaticFiles(t *testing.T) {
	root := t.TempDir()
	os.MkdirAll(filepath.Join(root, "api"), 0o755)
	os.WriteFile(filepath.Join(root, "api", "x"), []byte("file"), 0o644)
	os.WriteFile(filepath.Join(root, ".secret"), []byte("hidden"), 0o644)
	base := runServer(t, &WebService{DocRoot: root, Mounts: map[string]Mount{"/api/": {Handler: apiHandler()}}})
	if _, body := get(t, base+"/api/x", nil, "", ""); body != `{"path":"/api/x"}` {
		t.Errorf("expected the mount, got %q", body)
	}
	if resp, _ := get(t, base+"/.secret", nil, "", ""); resp.StatusCode == 200 {
		t.Errorf("a dot file was served")
	}
}

// TestNoStaticPublishesNothing checks an empty DocRoot with NoStatic does not
// serve the working directory: the exposure a program with no htdocs must not
// get. The mount still works.
func TestNoStaticPublishesNothing(t *testing.T) {
	root := t.TempDir()
	os.WriteFile(filepath.Join(root, "private.txt"), []byte("private"), 0o644)
	t.Chdir(root)
	base := runServer(t, &WebService{NoStatic: true, Mounts: map[string]Mount{"/api/": {Handler: apiHandler()}}})
	for _, target := range []string{"/private.txt", "/", "/index.html", "/../private.txt"} {
		if resp, body := get(t, base+target, nil, "", ""); resp.StatusCode != 404 || body == "private" {
			t.Errorf("%s: expected 404, got %d %q", target, resp.StatusCode, body)
		}
	}
	if resp, _ := get(t, base+"/api/x", nil, "", ""); resp.StatusCode != 200 {
		t.Errorf("expected the mount to answer, got %d", resp.StatusCode)
	}
}

// TestWithoutNoStaticTheDocRootIsStillServed pins the existing default: an
// empty DocRoot is the working directory unless NoStatic is set.
func TestWithoutNoStaticTheDocRootIsStillServed(t *testing.T) {
	root := t.TempDir()
	os.WriteFile(filepath.Join(root, "here.txt"), []byte("here"), 0o644)
	t.Chdir(root)
	base := runServer(t, &WebService{})
	if _, body := get(t, base+"/here.txt", nil, "", ""); body != "here" {
		t.Errorf("expected the working directory to be served, got %q", body)
	}
}

// TestMountCORSIsPerMount checks the service policy applies to what wsfn
// serves itself and not to a mount; a mount carries its own policy or none.
// None is the default, which keeps a JSON API unreadable from other origins.
func TestMountCORSIsPerMount(t *testing.T) {
	root := t.TempDir()
	os.WriteFile(filepath.Join(root, "app.js"), []byte("x"), 0o644)
	base := runServer(t, &WebService{
		DocRoot: root, // no [cors]: the default for files is any origin
		Mounts: map[string]Mount{
			"/api/":    {Handler: apiHandler()},                                                                  // none
			"/public/": {Handler: apiHandler(), CORS: &CORSPolicy{Origins: []string{"https://app.example.org"}}}, // its own
		},
	})
	origin := map[string]string{"Origin": "https://evil.example.com"}
	if resp, _ := get(t, base+"/app.js", origin, "", ""); resp.Header.Get("Access-Control-Allow-Origin") != "*" {
		t.Errorf("files should keep the service default, got %q", resp.Header.Get("Access-Control-Allow-Origin"))
	}
	if resp, _ := get(t, base+"/api/x", origin, "", ""); resp.Header.Get("Access-Control-Allow-Origin") != "" {
		t.Errorf("a mount with no policy sent CORS headers: %q", resp.Header.Get("Access-Control-Allow-Origin"))
	}
	if resp, _ := get(t, base+"/public/x", origin, "", ""); resp.Header.Get("Access-Control-Allow-Origin") != "" {
		t.Errorf("an origin the mount does not list was allowed: %q", resp.Header.Get("Access-Control-Allow-Origin"))
	}
	ok := map[string]string{"Origin": "https://app.example.org"}
	if resp, _ := get(t, base+"/public/x", ok, "", ""); resp.Header.Get("Access-Control-Allow-Origin") != "https://app.example.org" {
		t.Errorf("the mount's own policy was not applied: %q", resp.Header.Get("Access-Control-Allow-Origin"))
	}
}

// TestMountWithNoPolicyIgnoresAPreflight checks a preflight to a mount with no
// policy is not answered with an allow: the API stays closed to other origins.
func TestMountWithNoPolicyIgnoresAPreflight(t *testing.T) {
	base := runServer(t, &WebService{DocRoot: t.TempDir(), Mounts: map[string]Mount{"/api/": {Handler: apiHandler()}}})
	resp := send(t, "OPTIONS", base+"/api/x", map[string]string{
		"Origin": "https://evil.example.com", "Access-Control-Request-Method": "POST",
	})
	if resp.Header.Get("Access-Control-Allow-Origin") != "" || resp.Header.Get("Access-Control-Allow-Methods") != "" {
		t.Errorf("a preflight to a mount with no policy was allowed: %v", resp.Header)
	}
}

// TestMountsAreValidated checks a prefix that is not a path, or a nil handler,
// is a configuration error (78) at start.
func TestMountsAreValidated(t *testing.T) {
	bad := []map[string]Mount{
		{"api": {Handler: apiHandler()}},                        // no leading slash
		{"/api/": {}},                                           // no handler
		{"": {Handler: apiHandler()}},                           // empty prefix
		{"/api/": {Handler: apiHandler(), CORS: &CORSPolicy{}}}, // a policy with no origin (as for [cors])
	}
	for _, m := range bad {
		ws := &WebService{NoStatic: true, Http: &Service{Scheme: "http", Host: "127.0.0.1", Port: "0"}, Mounts: m}
		if got := runOrTimeout(t, ws); got != 78 {
			t.Errorf("%v: expected 78, got %d", m, got)
		}
	}
}

// TestMountsAreHeldToResponseHeaders checks the per-prefix response headers
// reach a mounted handler too.
func TestMountsAreHeldToResponseHeaders(t *testing.T) {
	base := runServer(t, &WebService{
		NoStatic:        true,
		Mounts:          map[string]Mount{"/api/": {Handler: apiHandler()}},
		ResponseHeaders: map[string]map[string]string{"/api/": {"Cache-Control": "no-store"}},
	})
	if resp, _ := get(t, base+"/api/x", nil, "", ""); resp.Header.Get("Cache-Control") != "no-store" {
		t.Errorf("expected the response header on a mount, got %q", resp.Header.Get("Cache-Control"))
	}
}

// TestNoStaticServesNoFiles checks no_static without any mount: the working
// directory is not published, a document root that is set is not served either,
// every other path is 404 (a JSON error when the client asks for JSON), and a
// proxied route and a redirect still work.
func TestNoStaticServesNoFiles(t *testing.T) {
	root := t.TempDir()
	os.WriteFile(filepath.Join(root, "private.txt"), []byte("private"), 0o644)
	os.WriteFile(filepath.Join(root, "index.html"), []byte("<h1>home</h1>"), 0o644)
	t.Chdir(root)
	backend, hits := countingBackend(t)

	// An empty DocRoot: the working directory must not be published.
	base := runServer(t, &WebService{
		NoStatic:     true,
		ReverseProxy: proxyRoute(t, "/api/", backend.URL+"/"),
		Redirects:    map[string]string{"/old/": "/api/new"},
	})
	for _, target := range []string{"/private.txt", "/", "/index.html", "/../private.txt", "/.git/config", "/.well-known/acme-challenge/abc"} {
		if resp, body := get(t, base+target, nil, "", ""); resp.StatusCode != 404 || strings.Contains(body, "private") || strings.Contains(body, "home") {
			t.Errorf("%s: expected 404, got %d %q", target, resp.StatusCode, body)
		}
	}
	resp, body := get(t, base+"/private.txt", map[string]string{"Accept": "application/json"}, "", "")
	if resp.StatusCode != 404 || !strings.Contains(body, `"status"`) {
		t.Errorf("expected the JSON error body for a client that asks for JSON, got %d %q", resp.StatusCode, body)
	}
	if resp, body := get(t, base+"/api/x", nil, "", ""); resp.StatusCode != 200 || body != "backend" || *hits != 1 {
		t.Errorf("the proxied route should still work, got %d %q hits=%d", resp.StatusCode, body, *hits)
	}
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	if r, err := client.Get(base + "/old/"); err != nil || r.StatusCode != 301 || r.Header.Get("Location") != "/api/new/" {
		t.Errorf("the redirect should still work, got %v %v", r, err)
	}

	// A DocRoot that is set loses to no_static.
	withRoot := runServer(t, &WebService{DocRoot: root, NoStatic: true})
	if resp, body := get(t, withRoot+"/private.txt", nil, "", ""); resp.StatusCode != 404 || strings.Contains(body, "private") {
		t.Errorf("a document root must not be served with no_static, got %d %q", resp.StatusCode, body)
	}
}

// TestNoStaticNeedsNoDocumentRoot checks a service with no files does not need
// a document root that exists: a program that embeds the package and serves
// none has no directory to name.
func TestNoStaticNeedsNoDocumentRoot(t *testing.T) {
	base := runServer(t, &WebService{DocRoot: filepath.Join(t.TempDir(), "does-not-exist"), NoStatic: true})
	if resp, _ := get(t, base+"/x", nil, "", ""); resp.StatusCode != 404 {
		t.Errorf("expected 404, got %d", resp.StatusCode)
	}
	// Without no_static the same document root is refused (exit 66).
	ws := &WebService{DocRoot: filepath.Join(t.TempDir(), "does-not-exist"), Http: &Service{Scheme: "http", Host: "127.0.0.1", Port: "0"}}
	if got := runOrTimeout(t, ws); got != 66 {
		t.Errorf("a missing document root should be exit 66 without no_static, got %d", got)
	}
}

// TestMountBeatsAProxyRouteAndTheLongerMountWins checks a mount wins over a
// reverse proxy route for the same prefix, and of two mounts the longer prefix
// answers.
func TestMountBeatsAProxyRouteAndTheLongerMountWins(t *testing.T) {
	backend, hits := countingBackend(t)
	named := func(name string) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, name) })
	}
	base := runServer(t, &WebService{
		NoStatic:     true,
		ReverseProxy: proxyRoute(t, "/api/", backend.URL+"/"),
		Mounts: map[string]Mount{
			"/api/":    {Handler: named("api")},
			"/api/v2/": {Handler: named("v2")},
		},
	})
	for path, want := range map[string]string{"/api/x": "api", "/api/v2/x": "v2", "/api/v2": "v2"} {
		if _, body := get(t, base+path, nil, "", ""); body != want {
			t.Errorf("%s: expected %q, got %q", path, want, body)
		}
	}
	if *hits != 0 {
		t.Errorf("the proxied backend was reached %d times; the mount should win", *hits)
	}
}

// TestMountsAndABroadCORSRoute checks a cors_routes entry for "/" reaches a
// mount that has no policy of its own, as DR-0011 says (a mount sends none only
// when no entry covers it), and the mount's own policy still beats the entry.
func TestMountsAndABroadCORSRoute(t *testing.T) {
	base := runServer(t, &WebService{
		NoStatic:   true,
		CORSRoutes: map[string]*CORSPolicy{"/": {Origins: []string{"https://broad.example.org"}}},
		Mounts: map[string]Mount{
			"/plain/": {Handler: apiHandler()},
			"/own/":   {Handler: apiHandler(), CORS: &CORSPolicy{Origins: []string{"https://own.example.org"}}},
		},
	})
	for _, tt := range []struct{ path, origin, want string }{
		{"/plain/x", "https://broad.example.org", "https://broad.example.org"},
		{"/plain/x", "https://own.example.org", ""},
		{"/own/x", "https://own.example.org", "https://own.example.org"},
		{"/own/x", "https://broad.example.org", ""},
	} {
		if got := acao(t, base+tt.path, tt.origin); got != tt.want {
			t.Errorf("%s from %s: expected %q, got %q", tt.path, tt.origin, tt.want, got)
		}
	}
}

// TestMountPreflight checks a preflight to a mount with a policy is answered by
// the policy and does not reach the handler, and one to a mount with none goes
// to the handler, which is the program's to answer.
func TestMountPreflight(t *testing.T) {
	var calls int32
	counted := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&calls, 1)
		w.WriteHeader(http.StatusNoContent)
	})
	base := runServer(t, &WebService{
		NoStatic: true,
		Mounts: map[string]Mount{
			"/open/":   {Handler: counted, CORS: &CORSPolicy{Origins: []string{"https://app.example.org"}, Methods: []string{"GET", "POST"}}},
			"/closed/": {Handler: counted},
		},
	})
	preflight := map[string]string{"Origin": "https://app.example.org", "Access-Control-Request-Method": "POST"}
	resp := send(t, "OPTIONS", base+"/open/x", preflight)
	if resp.Header.Get("Access-Control-Allow-Origin") != "https://app.example.org" || !strings.Contains(resp.Header.Get("Access-Control-Allow-Methods"), "POST") {
		t.Errorf("the mount's policy did not answer its preflight: %v", resp.Header)
	}
	if atomic.LoadInt32(&calls) != 0 {
		t.Errorf("a preflight answered by the policy reached the handler")
	}
	resp = send(t, "OPTIONS", base+"/closed/x", preflight)
	if resp.Header.Get("Access-Control-Allow-Origin") != "" || atomic.LoadInt32(&calls) != 1 {
		t.Errorf("a preflight to a mount with no policy should reach the handler and be allowed nothing: calls=%d %v", calls, resp.Header)
	}
}

// TestMountPrefixWithoutASlash checks a mount prefix written without its
// trailing slash covers the directory and what is under it and not a directory
// that only starts with the same letters, for the handler and for its CORS.
func TestMountPrefixWithoutASlash(t *testing.T) {
	base := runServer(t, &WebService{
		NoStatic: true,
		Mounts:   map[string]Mount{"/api": {Handler: apiHandler(), CORS: &CORSPolicy{Origins: []string{"https://app.example.org"}}}},
	})
	if _, body := get(t, base+"/api/x", nil, "", ""); body != `{"path":"/api/x"}` {
		t.Errorf("/api/x: expected the mount, got %q", body)
	}
	if resp, _ := get(t, base+"/apifoo/x", nil, "", ""); resp.StatusCode != 404 {
		t.Errorf("/apifoo/x is not under /api: expected 404, got %d", resp.StatusCode)
	}
	if got := acao(t, base+"/api/x", "https://app.example.org"); got != "https://app.example.org" {
		t.Errorf("the mount's policy should cover /api/x, got %q", got)
	}
	if got := acao(t, base+"/apifoo/x", "https://app.example.org"); got != "*" {
		t.Errorf("/apifoo/x is not mounted and keeps the service default, got %q", got)
	}
}
