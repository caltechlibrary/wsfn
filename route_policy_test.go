package wsfn

import (
	"bytes"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

// Tests for per-route user lists (access.route_users) and per-route CORS
// (cors_routes), wsfn/DR-0011. The mount, remote-user and response-header
// tests are in mounts_test.go and response_headers_test.go.

// usersAccess returns an access object with the users named, all with the
// password "secret", the routes that need any login, and the per-route lists.
func usersAccess(routes []string, routeUsers map[string][]string, users ...string) *Access {
	a := &Access{AuthType: "basic", Encryption: "argon2id", AuthName: "test", Routes: routes, RouteUsers: routeUsers}
	for _, u := range users {
		a.UpdateAccess(u, "secret")
	}
	return a
}

// countingBackend answers 200 and counts the requests it got.
func countingBackend(t *testing.T) (*httptest.Server, *int32) {
	t.Helper()
	var n int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&n, 1)
		w.Write([]byte("backend"))
	}))
	t.Cleanup(srv.Close)
	return srv, &n
}

func status(t *testing.T, url, user, pass string) int {
	t.Helper()
	resp, _ := get(t, url, nil, user, pass)
	return resp.StatusCode
}

// ============================================================================
// access.route_users
// ============================================================================

// TestRouteUsersAdmitOnlyListedUsers checks the list: a listed user gets in, a
// user who can log in but is not listed is refused, and a path under no list
// and no route stays open.
//
// NOTE: this assumes a rule DR-0011 does not state. wsfn/DR-0007 says an
// [access] section with no routes protects every path; here routes is empty and
// route_users is not, and /open/ must stay open (the apps case: web root open,
// each application protected). So "no routes" means "every path" only when
// route_users is empty too. That is wsfn/DR-0012.
func TestRouteUsersAdmitOnlyListedUsers(t *testing.T) {
	root := t.TempDir()
	for _, d := range []string{"cold", "tms", "open"} {
		os.MkdirAll(filepath.Join(root, d), 0o755)
		os.WriteFile(filepath.Join(root, d, "x.txt"), []byte(d), 0o644)
	}
	base := runServer(t, &WebService{DocRoot: root, Access: usersAccess(nil, map[string][]string{
		"/cold/": {"alice"}, "/tms/": {"alice", "bob"},
	}, "alice", "bob", "carol")})
	tests := []struct {
		path, user, pass string
		want             int
	}{
		{"/cold/x.txt", "alice", "secret", 200},
		{"/cold/x.txt", "bob", "secret", 403},   // valid login, not on the list
		{"/cold/x.txt", "carol", "secret", 403}, // in the access file, on no list
		{"/tms/x.txt", "bob", "secret", 200},
		{"/tms/x.txt", "carol", "secret", 403},
		{"/cold/x.txt", "", "", 401},             // no credentials
		{"/cold/x.txt", "alice", "wrong", 401},   // wrong password is never 403
		{"/cold/x.txt", "nobody", "secret", 401}, // unknown user is never 403
		{"/cold/x.txt", "Alice", "secret", 401},  // names match with case
		{"/open/x.txt", "", "", 200},             // the web root and other paths stay open
		{"/open/x.txt", "carol", "secret", 200},
	}
	for _, tt := range tests {
		if got := status(t, base+tt.path, tt.user, tt.pass); got != tt.want {
			t.Errorf("%s as %q/%q: expected %d, got %d", tt.path, tt.user, tt.pass, tt.want, got)
		}
	}
}

// TestRouteUsersRefusalIs403WithoutAChallenge checks what a refused user sees:
// the workspace error body, no-store, and no WWW-Authenticate, so a browser
// does not ask again for what a different password cannot fix. A 401 still
// carries the challenge.
func TestRouteUsersRefusalIs403WithoutAChallenge(t *testing.T) {
	base := runServer(t, &WebService{DocRoot: t.TempDir(), Access: usersAccess(nil, map[string][]string{"/cold/": {"alice"}}, "alice", "bob")})
	resp, body := get(t, base+"/cold/x", map[string]string{"Accept": "application/json"}, "bob", "secret")
	if resp.StatusCode != 403 {
		t.Fatalf("expected 403, got %d", resp.StatusCode)
	}
	if v := resp.Header.Get("WWW-Authenticate"); v != "" {
		t.Errorf("a 403 must not carry a challenge, got %q", v)
	}
	if got := resp.Header.Get("Cache-Control"); got != "no-store" {
		t.Errorf("expected Cache-Control no-store, got %q", got)
	}
	if !strings.Contains(body, `"status"`) || !strings.Contains(body, "403") {
		t.Errorf("expected the workspace error body with status 403, got %q", body)
	}
	if strings.Contains(body, "bob") || strings.Contains(body, "alice") {
		t.Errorf("the error body names a user: %q", body)
	}
	// A client that does not ask for JSON gets plain text, as for every error.
	if _, plain := get(t, base+"/cold/x", nil, "bob", "secret"); strings.TrimSpace(plain) != "Forbidden" {
		t.Errorf("expected the plain text Forbidden, got %q", plain)
	}
	resp, _ = get(t, base+"/cold/x", nil, "", "")
	if resp.StatusCode != 401 || resp.Header.Get("WWW-Authenticate") == "" {
		t.Errorf("a 401 keeps its challenge, got %d %q", resp.StatusCode, resp.Header.Get("WWW-Authenticate"))
	}
}

// TestRouteUsersLongestPrefixWins checks nested lists: the longest prefix
// covering a path decides, and a routes entry (any user) never widens a list
// that covers the same path.
func TestRouteUsersLongestPrefixWins(t *testing.T) {
	root := t.TempDir()
	os.MkdirAll(filepath.Join(root, "apps", "cold"), 0o755)
	os.WriteFile(filepath.Join(root, "apps", "y.txt"), []byte("y"), 0o644)
	os.WriteFile(filepath.Join(root, "apps", "cold", "x.txt"), []byte("x"), 0o644)
	base := runServer(t, &WebService{DocRoot: root, Access: usersAccess(
		[]string{"/apps/cold/"}, // any user, but a list covers it
		map[string][]string{"/apps/": {"alice"}, "/apps/cold/": {"bob"}},
		"alice", "bob", "carol")})
	tests := []struct {
		path, user string
		want       int
	}{
		{"/apps/y.txt", "alice", 200},
		{"/apps/y.txt", "bob", 403},
		{"/apps/cold/x.txt", "bob", 200},
		{"/apps/cold/x.txt", "alice", 403}, // the narrower list replaces the wider one
		{"/apps/cold/x.txt", "carol", 403}, // routes would admit carol; a list covers the path
	}
	for _, tt := range tests {
		if got := status(t, base+tt.path, tt.user, "secret"); got != tt.want {
			t.Errorf("%s as %s: expected %d, got %d", tt.path, tt.user, tt.want, got)
		}
	}
}

// TestRouteUsersMatchTheCleanPathAndWholeNames checks a list cannot be skipped
// with a dirty path (as wsfn/DR-0007 does for routes) and does not cover a
// directory that only starts with the same letters.
func TestRouteUsersMatchTheCleanPathAndWholeNames(t *testing.T) {
	root := t.TempDir()
	for _, d := range []string{"cold", "coldfoo", "public"} {
		os.MkdirAll(filepath.Join(root, d), 0o755)
		os.WriteFile(filepath.Join(root, d, "x.txt"), []byte(d), 0o644)
	}
	base := runServer(t, &WebService{DocRoot: root, Access: usersAccess(nil, map[string][]string{"/cold/": {"alice"}}, "alice", "bob")})
	for _, target := range []string{"/cold/x.txt", "/public/../cold/x.txt", "/./cold/x.txt", "//cold/x.txt", "/cold/../cold/x.txt"} {
		if got := status(t, base+target, "bob", "secret"); got != 403 {
			t.Errorf("%s as bob: expected 403, got %d", target, got)
		}
	}
	if got := status(t, base+"/coldfoo/x.txt", "", ""); got != 200 {
		t.Errorf("/coldfoo/ is not under /cold/: expected 200, got %d", got)
	}
}

// TestRouteUsersGuardAProxiedBackend checks a refused request never reaches the
// backend, and that for an allowed one the backend is told who it is (with
// remote_user_header), so COLD, TMS and DIBS each get their own list.
func TestRouteUsersGuardAProxiedBackend(t *testing.T) {
	cold, coldHits := countingBackend(t)
	tms, tmsHits := countingBackend(t)
	base := runServer(t, &WebService{
		DocRoot: t.TempDir(),
		Access: usersAccess(nil, map[string][]string{
			"/cold/": {"alice"}, "/tms/": {"bob"},
		}, "alice", "bob"),
		ReverseProxy: func() *ReverseProxyService {
			rps := proxyRoute(t, "/cold/", cold.URL+"/")
			if err := rps.AddReverseProxyRoute("/tms/", tms.URL+"/"); err != nil {
				t.Fatal(err)
			}
			return rps
		}(),
		RemoteUserHeader: "X-Remote-User",
	})
	if got := status(t, base+"/cold/x", "bob", "secret"); got != 403 {
		t.Errorf("bob at /cold/: expected 403, got %d", got)
	}
	if got := status(t, base+"/tms/x", "alice", "secret"); got != 403 {
		t.Errorf("alice at /tms/: expected 403, got %d", got)
	}
	if *coldHits != 0 || *tmsHits != 0 {
		t.Errorf("a refused request reached a backend: cold=%d tms=%d", *coldHits, *tmsHits)
	}
	if got := status(t, base+"/cold/x", "alice", "secret"); got != 200 || *coldHits != 1 {
		t.Errorf("alice at /cold/: expected 200 and one hit, got %d and %d", got, *coldHits)
	}
	if got := status(t, base+"/tms/x", "bob", "secret"); got != 200 || *tmsHits != 1 {
		t.Errorf("bob at /tms/: expected 200 and one hit, got %d and %d", got, *tmsHits)
	}
}

// TestRouteUsersGuardAMountAndARedirect checks the list covers a mounted
// handler and a redirect, not only files.
func TestRouteUsersGuardAMountAndARedirect(t *testing.T) {
	var reached int32
	base := runServer(t, &WebService{
		DocRoot: t.TempDir(),
		Access:  usersAccess(nil, map[string][]string{"/api/": {"alice"}, "/old/": {"alice"}}, "alice", "bob"),
		Mounts: map[string]Mount{"/api/": {Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			atomic.AddInt32(&reached, 1)
		})}},
		Redirects: map[string]string{"/old/": "/new/"},
	})
	if got := status(t, base+"/api/x", "bob", "secret"); got != 403 || reached != 0 {
		t.Errorf("bob at a mount: expected 403 and no call, got %d and %d", got, reached)
	}
	if got := status(t, base+"/api/x", "alice", "secret"); got != 200 || reached != 1 {
		t.Errorf("alice at a mount: expected 200 and one call, got %d and %d", got, reached)
	}
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	req, _ := http.NewRequest("GET", base+"/old/", nil)
	req.SetBasicAuth("bob", "secret")
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 403 {
		t.Errorf("bob at a redirect under a list: expected 403, not the redirect, got %d", resp.StatusCode)
	}
}

// TestRouteUsersAreValidated checks the refusals at start (exit 78): a user the
// access file does not have, an empty list, and a prefix with no leading slash.
func TestRouteUsersAreValidated(t *testing.T) {
	bad := map[string]map[string][]string{
		"unknown user": {"/cold/": {"alice", "mallory"}},
		"empty list":   {"/cold/": {}},
		"no slash":     {"cold/": {"alice"}},
		"empty prefix": {"": {"alice"}},
		"empty name":   {"/cold/": {"alice", ""}},
		"case differs": {"/cold/": {"Alice"}},
	}
	for name, lists := range bad {
		a := usersAccess(nil, lists, "alice")
		if err := a.Validate(); err == nil || ExitCode(err) != 78 {
			t.Errorf("%s: expected a configuration error (78) from Validate, got %v", name, err)
		}
		ws := &WebService{DocRoot: t.TempDir(), Http: &Service{Scheme: "http", Host: "127.0.0.1", Port: "0"}, Access: a}
		if got := runOrTimeout(t, ws); got != 78 {
			t.Errorf("%s: expected Run to exit 78, got %d", name, got)
		}
	}
	good := usersAccess(nil, map[string][]string{"/cold/": {"alice"}}, "alice")
	if err := good.Validate(); err != nil {
		t.Errorf("a good list was refused: %v", err)
	}
}

// TestRouteUsersLoadFromAnAccessFile checks the table loads from TOML and JSON.
func TestRouteUsersLoadFromAnAccessFile(t *testing.T) {
	dir := t.TempDir()
	a := usersAccess(nil, nil, "alice", "bob")
	secrets := map[string]string{}
	for u, s := range a.Map {
		secrets[u] = s.Hash
	}
	toml := "auth_type = \"basic\"\nencryption = \"argon2id\"\nroutes = []\n" +
		"[route_users]\n\"/cold/\" = [\"alice\"]\n\"/tms/\" = [\"alice\", \"bob\"]\n"
	for u, h := range secrets {
		toml += "[access." + u + "]\nhash = \"" + h + "\"\n"
	}
	p := filepath.Join(dir, "access.toml")
	os.WriteFile(p, []byte(toml), 0o600)
	got, err := LoadAccess(p)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.RouteUsers["/tms/"]) != 2 || got.RouteUsers["/cold/"][0] != "alice" {
		t.Errorf("TOML did not load: %+v", got.RouteUsers)
	}
	pj := filepath.Join(dir, "access.json")
	os.WriteFile(pj, []byte(`{"auth_type":"basic","encryption":"argon2id","route_users":{"/cold/":["alice"]},"access":{"alice":{"hash":"`+secrets["alice"]+`"}}}`), 0o600)
	got, err = LoadAccess(pj)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.RouteUsers["/cold/"]) != 1 {
		t.Errorf("JSON did not load: %+v", got.RouteUsers)
	}
}

// ============================================================================
// cors_routes
// ============================================================================

func acao(t *testing.T, url, origin string) string {
	t.Helper()
	resp, _ := get(t, url, map[string]string{"Origin": origin}, "", "")
	return resp.Header.Get("Access-Control-Allow-Origin")
}

// TestCORSRoutesChoosePolicyByPrefix checks the policy is the longest matching
// cors_routes prefix, and the service policy for a path no entry covers; off
// sends nothing.
func TestCORSRoutesChoosePolicyByPrefix(t *testing.T) {
	root := t.TempDir()
	for _, d := range []string{"api", "app", "app/open", "site"} {
		os.MkdirAll(filepath.Join(root, d), 0o755)
		os.WriteFile(filepath.Join(root, d, "x.txt"), []byte("x"), 0o644)
	}
	base := runServer(t, &WebService{
		DocRoot: root,
		CORS:    &CORSPolicy{Origins: []string{"https://site.example.org"}},
		CORSRoutes: map[string]*CORSPolicy{
			"/api/":      {Off: true},
			"/app/":      {Origins: []string{"https://app.example.org"}},
			"/app/open/": {Origins: []string{"*"}},
		},
	})
	other := "https://evil.example.com"
	tests := []struct{ path, origin, want string }{
		{"/site/x.txt", "https://site.example.org", "https://site.example.org"}, // [cors] for the rest
		{"/site/x.txt", other, ""},
		{"/api/x.txt", "https://site.example.org", ""}, // off beats the service policy
		{"/api/x.txt", other, ""},
		{"/app/x.txt", "https://app.example.org", "https://app.example.org"},
		{"/app/x.txt", "https://site.example.org", ""}, // [cors] does not apply under /app/
		{"/app/open/x.txt", other, "*"},                // the longer prefix wins
	}
	for _, tt := range tests {
		if got := acao(t, base+tt.path, tt.origin); got != tt.want {
			t.Errorf("%s from %s: expected %q, got %q", tt.path, tt.origin, tt.want, got)
		}
	}
}

// TestCORSRoutesDefaultToAnyOriginWithoutACorsSection checks a route entry does
// not change the default for the rest of the site: with no [cors] it is any
// origin, as before.
func TestCORSRoutesDefaultToAnyOriginWithoutACorsSection(t *testing.T) {
	root := t.TempDir()
	os.MkdirAll(filepath.Join(root, "api"), 0o755)
	os.WriteFile(filepath.Join(root, "api", "x.txt"), []byte("x"), 0o644)
	os.WriteFile(filepath.Join(root, "y.txt"), []byte("y"), 0o644)
	base := runServer(t, &WebService{DocRoot: root, CORSRoutes: map[string]*CORSPolicy{"/api/": {Off: true}}})
	if got := acao(t, base+"/y.txt", "https://any.example.com"); got != "*" {
		t.Errorf("the default for the rest of the site changed: %q", got)
	}
	if got := acao(t, base+"/api/x.txt", "https://any.example.com"); got != "" {
		t.Errorf("off should send nothing, got %q", got)
	}
}

// TestCORSRoutesOffAnswersNoPreflight checks a preflight to an off route is not
// answered with an allow, and a proxied route is covered like a file.
func TestCORSRoutesOffAnswersNoPreflight(t *testing.T) {
	backend, _ := countingBackend(t)
	base := runServer(t, &WebService{
		DocRoot:      t.TempDir(),
		ReverseProxy: proxyRoute(t, "/api/", backend.URL+"/"),
		CORSRoutes:   map[string]*CORSPolicy{"/api/": {Off: true}},
	})
	resp := send(t, "OPTIONS", base+"/api/x", map[string]string{
		"Origin": "https://evil.example.com", "Access-Control-Request-Method": "POST",
	})
	if resp.Header.Get("Access-Control-Allow-Origin") != "" || resp.Header.Get("Access-Control-Allow-Methods") != "" {
		t.Errorf("a preflight to an off route was allowed: %v", resp.Header)
	}
	if got := acao(t, base+"/api/x", "https://evil.example.com"); got != "" {
		t.Errorf("a proxied route under an off entry sent CORS headers: %q", got)
	}
}

// TestCORSRoutesAndMounts checks the precedence of DR-0011: a mount's own
// policy beats a cors_routes entry, a cors_routes entry gives a mount with no
// policy of its own that policy, and a mount no entry covers sends none.
func TestCORSRoutesAndMounts(t *testing.T) {
	base := runServer(t, &WebService{
		DocRoot: t.TempDir(),
		CORSRoutes: map[string]*CORSPolicy{
			"/own/":   {Origins: []string{"https://route.example.org"}},
			"/entry/": {Origins: []string{"https://route.example.org"}},
		},
		Mounts: map[string]Mount{
			"/own/":     {Handler: apiHandler(), CORS: &CORSPolicy{Origins: []string{"https://mount.example.org"}}},
			"/entry/":   {Handler: apiHandler()},
			"/nothing/": {Handler: apiHandler()},
		},
	})
	tests := []struct{ path, origin, want string }{
		{"/own/x", "https://mount.example.org", "https://mount.example.org"},
		{"/own/x", "https://route.example.org", ""}, // the mount's policy replaces the entry
		{"/entry/x", "https://route.example.org", "https://route.example.org"},
		{"/nothing/x", "https://route.example.org", ""},
		{"/nothing/x", "https://mount.example.org", ""},
	}
	for _, tt := range tests {
		if got := acao(t, base+tt.path, tt.origin); got != tt.want {
			t.Errorf("%s from %s: expected %q, got %q", tt.path, tt.origin, tt.want, got)
		}
	}
}

// TestCORSRoutesAreValidated checks the refusals at start (exit 78): an entry
// with no origin and not off, off with another field, a bad origin, and a
// prefix with no leading slash.
func TestCORSRoutesAreValidated(t *testing.T) {
	bad := map[string]map[string]*CORSPolicy{
		"no origin":             {"/api/": {}},
		"methods but no origin": {"/api/": {Methods: []string{"GET"}}},
		"off with an origin":    {"/api/": {Off: true, Origins: []string{"*"}}},
		"off with methods":      {"/api/": {Off: true, Methods: []string{"GET"}}},
		"bad origin":            {"/api/": {Origins: []string{"https://*.edu"}}},
		"credentials and *":     {"/api/": {Origins: []string{"*"}, AllowCredentials: true}},
		"no slash":              {"api/": {Off: true}},
		"empty prefix":          {"": {Off: true}},
		"nil entry":             {"/api/": nil},
	}
	for name, routes := range bad {
		ws := &WebService{DocRoot: t.TempDir(), Http: &Service{Scheme: "http", Host: "127.0.0.1", Port: "0"}, CORSRoutes: routes}
		if got := runOrTimeout(t, ws); got != 78 {
			t.Errorf("%s: expected 78, got %d", name, got)
		}
	}
}

// TestCORSRoutesLoadWithConfiguration checks the table loads from TOML and
// JSON, off included.
func TestCORSRoutesLoadWithConfiguration(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "w.toml")
	os.WriteFile(p, []byte("htdocs = \".\"\n[cors_routes.\"/api/\"]\noff = true\n[cors_routes.\"/app/\"]\norigins = [\"https://app.example.org\"]\n"), 0o600)
	ws, err := LoadWebService(p)
	if err != nil {
		t.Fatal(err)
	}
	if !ws.CORSRoutes["/api/"].Off || ws.CORSRoutes["/app/"].Origins[0] != "https://app.example.org" {
		t.Errorf("TOML did not load: %+v", ws.CORSRoutes)
	}
	pj := filepath.Join(dir, "w.json")
	os.WriteFile(pj, []byte(`{"htdocs":".","cors_routes":{"/api/":{"off":true}}}`), 0o600)
	ws, err = LoadWebService(pj)
	if err != nil {
		t.Fatal(err)
	}
	if !ws.CORSRoutes["/api/"].Off {
		t.Errorf("JSON did not load: %+v", ws.CORSRoutes)
	}
}

// ============================================================================
// wsfn/DR-0012: when "no routes" still means every path
// ============================================================================

// TestRouteUsersWithRoutesSlashKeepTheSiteClosed checks routes = ["/"] with
// route_users: every path needs a login, and a list still decides where it
// covers. This is how a site says "everything behind a login, some of it for
// named users".
func TestRouteUsersWithRoutesSlashKeepTheSiteClosed(t *testing.T) {
	root := t.TempDir()
	os.MkdirAll(filepath.Join(root, "cold"), 0o755)
	os.WriteFile(filepath.Join(root, "cold", "x.txt"), []byte("x"), 0o644)
	os.WriteFile(filepath.Join(root, "y.txt"), []byte("y"), 0o644)
	base := runServer(t, &WebService{DocRoot: root, Access: usersAccess(
		[]string{"/"}, map[string][]string{"/cold/": {"alice"}}, "alice", "bob")})
	tests := []struct {
		path, user, pass string
		want             int
	}{
		{"/y.txt", "", "", 401},          // routes = ["/"] closes the root
		{"/y.txt", "bob", "secret", 200}, // any user in the access file
		{"/cold/x.txt", "", "", 401},
		{"/cold/x.txt", "bob", "secret", 403}, // the list decides where it covers
		{"/cold/x.txt", "alice", "secret", 200},
	}
	for _, tt := range tests {
		if got := status(t, base+tt.path, tt.user, tt.pass); got != tt.want {
			t.Errorf("%s as %q: expected %d, got %d", tt.path, tt.user, tt.want, got)
		}
	}
}

// TestAccessStartupLogSaysWhatIsProtected checks the server logs, when it
// starts, which prefixes need a login and which need a list, or that every path
// needs a login, so a site more open than its author meant shows it.
func TestAccessStartupLogSaysWhatIsProtected(t *testing.T) {
	logged := func(a *Access) string {
		var buf lockedBuffer
		log.SetOutput(&buf)
		defer log.SetOutput(os.Stderr)
		runServer(t, &WebService{DocRoot: t.TempDir(), Access: a})
		return buf.String()
	}
	got := logged(usersAccess([]string{"/tms/"}, map[string][]string{"/cold/": {"alice", "bob"}}, "alice", "bob"))
	for _, want := range []string{"access:", "/tms/", "/cold/", "list"} {
		if !strings.Contains(got, want) {
			t.Errorf("the start-up log should mention %q, got:\n%s", want, got)
		}
	}
	if strings.Contains(got, "every path") {
		t.Errorf("the log says every path needs a login when only two prefixes do:\n%s", got)
	}
	got = logged(usersAccess(nil, nil, "alice"))
	if !strings.Contains(got, "access:") || !strings.Contains(got, "every path") {
		t.Errorf("with no routes and no route_users the log should say every path needs a login, got:\n%s", got)
	}
}

// lockedBuffer is a bytes.Buffer safe to write from the server's goroutine and
// read from the test.
type lockedBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

// TestRouteUsersAndTheAccessCommands checks what the help says about them:
// setting a password and writing the file keep route_users, and removing a user
// a list names leaves a file that does not load (exit 78, naming the user).
func TestRouteUsersAndTheAccessCommands(t *testing.T) {
	dir := t.TempDir()
	for _, ext := range []string{"toml", "json"} {
		p := filepath.Join(dir, "access."+ext)
		a := usersAccess([]string{"/tms/"}, map[string][]string{"/cold/": {"alice", "bob"}}, "alice", "bob")
		if err := a.DumpAccess(p); err != nil {
			t.Fatal(err)
		}
		loaded, err := LoadAccess(p)
		if err != nil {
			t.Fatalf("%s: %v", ext, err)
		}
		loaded.UpdateAccess("alice", "another")
		if err := loaded.DumpAccess(p); err != nil {
			t.Fatal(err)
		}
		again, err := LoadAccess(p)
		if err != nil || len(again.RouteUsers["/cold/"]) != 2 {
			t.Errorf("%s: update lost route_users: %v %+v", ext, err, again)
		}
		again.RemoveAccess("bob")
		if err := again.DumpAccess(p); err != nil {
			t.Fatal(err)
		}
		if _, err := LoadAccess(p); err == nil || ExitCode(err) != 78 || !strings.Contains(err.Error(), "bob") {
			t.Errorf("%s: removing a listed user should leave a file that fails to load (78) naming bob, got %v", ext, err)
		}
	}
}

// ============================================================================
// Gaps found by mutation (2026-12-02)
// ============================================================================

// TestRouteUsersPrefixWithoutASlash checks a route_users prefix written without
// its trailing slash covers the directory and what is under it, and not a
// directory that only starts with the same letters.
func TestRouteUsersPrefixWithoutASlash(t *testing.T) {
	root := t.TempDir()
	for _, d := range []string{"cold", "coldfoo"} {
		os.MkdirAll(filepath.Join(root, d), 0o755)
		os.WriteFile(filepath.Join(root, d, "x.txt"), []byte(d), 0o644)
	}
	base := runServer(t, &WebService{DocRoot: root, Access: usersAccess(nil, map[string][]string{"/cold": {"alice"}}, "alice", "bob")})
	if got := status(t, base+"/cold/x.txt", "bob", "secret"); got != 403 {
		t.Errorf("/cold/x.txt as bob: expected 403, got %d", got)
	}
	if got := status(t, base+"/cold/x.txt", "alice", "secret"); got != 200 {
		t.Errorf("/cold/x.txt as alice: expected 200, got %d", got)
	}
	if got := status(t, base+"/coldfoo/x.txt", "", ""); got != 200 {
		t.Errorf("/coldfoo/x.txt is not under /cold: expected 200, got %d", got)
	}
}

// TestAccessStartupLogSaysEveryPathForRoutesSlash checks routes = ["/"] is
// reported as every path needing a login, as it is.
func TestAccessStartupLogSaysEveryPathForRoutesSlash(t *testing.T) {
	var buf lockedBuffer
	log.SetOutput(&buf)
	defer log.SetOutput(os.Stderr)
	runServer(t, &WebService{DocRoot: t.TempDir(), Access: usersAccess([]string{"/"}, map[string][]string{"/cold/": {"alice"}}, "alice")})
	if got := buf.String(); !strings.Contains(got, "every path") {
		t.Errorf("routes = [\"/\"] should be logged as every path needing a login, got:\n%s", got)
	}
}

// TestCORSRoutesPrefixWithoutASlashAndDirtyPaths checks a cors_routes prefix
// written without its trailing slash covers the directory and what is under it
// and not a directory that only starts with the same letters, and that a path
// is cleaned before it is compared, so /x/../api/ is /api/.
func TestCORSRoutesPrefixWithoutASlashAndDirtyPaths(t *testing.T) {
	root := t.TempDir()
	for _, d := range []string{"api", "apifoo"} {
		os.MkdirAll(filepath.Join(root, d), 0o755)
		os.WriteFile(filepath.Join(root, d, "x.txt"), []byte("x"), 0o644)
	}
	base := runServer(t, &WebService{DocRoot: root, CORSRoutes: map[string]*CORSPolicy{"/api": {Off: true}}})
	other := "https://any.example.com"
	if got := acao(t, base+"/api/x.txt", other); got != "" {
		t.Errorf("/api/x.txt: expected no CORS headers, got %q", got)
	}
	if got := acao(t, base+"/apifoo/x.txt", other); got != "*" {
		t.Errorf("/apifoo/x.txt is not under /api: expected the default, got %q", got)
	}
	// The first answer is what counts: the server redirects a dirty path to the
	// clean one, and a client that follows it would see only the second answer.
	noFollow := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	for _, target := range []string{"/x/../api/x.txt", "/./api/x.txt", "//api/x.txt"} {
		req, _ := http.NewRequest("GET", base+target, nil)
		req.Header.Set("Origin", other)
		resp, err := noFollow.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if got := resp.Header.Get("Access-Control-Allow-Origin"); got != "" {
			t.Errorf("%s: expected the /api rule to apply to the cleaned path, got %q", target, got)
		}
	}
}

// TestCORSRoutesOffTakesNoOtherSetting checks off = true with any other setting
// is exit 78, each setting in turn, and off on the service's own [cors].
func TestCORSRoutesOffTakesNoOtherSetting(t *testing.T) {
	others := map[string]*CORSPolicy{
		"origin":            {Off: true, Origin: "https://a.example.org"},
		"origins":           {Off: true, Origins: []string{"*"}},
		"methods":           {Off: true, Methods: []string{"GET"}},
		"options":           {Off: true, Options: []string{"GET"}},
		"headers":           {Off: true, Headers: []string{"Authorization"}},
		"exposed headers":   {Off: true, ExposedHeaders: []string{"X-Id"}},
		"allow credentials": {Off: true, AllowCredentials: true},
		"max age":           {Off: true, MaxAge: 60},
	}
	for name, policy := range others {
		if err := validateCORSRoutes(map[string]*CORSPolicy{"/api/": policy}); err == nil || ExitCode(err) != 78 {
			t.Errorf("off with %s: expected 78, got %v", name, err)
		}
	}
	if err := validateCORSRoutes(map[string]*CORSPolicy{"/api/": {Off: true}}); err != nil {
		t.Errorf("off alone was refused: %v", err)
	}
	ws := &WebService{DocRoot: t.TempDir(), Http: &Service{Scheme: "http", Host: "127.0.0.1", Port: "0"},
		CORS: &CORSPolicy{Off: true, Origins: []string{"*"}}}
	if got := runOrTimeout(t, ws); got != 78 {
		t.Errorf("off on [cors]: expected 78, got %d", got)
	}
}
