package wsfn

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// staticSite makes a document root and returns the handler chain Run builds
// for it: StaticRouter, then MarkdownWebRouter, then the static file server.
func staticSite(t *testing.T) http.Handler {
	t.Helper()
	root := t.TempDir()
	for name, body := range map[string]string{
		"index.html":     "<h1>home</h1>",
		"file.txt":       "0123456789",
		"dir/index.html": "<h1>dir</h1>",
		".git/config":    "secret",
	} {
		p := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	fs, err := MakeSafeFileSystem(root)
	if err != nil {
		t.Fatal(err)
	}
	return StaticRouter(MarkdownWebRouter(fs, StaticMethodRouter(http.FileServer(fs))))
}

// do sends one request through handler and returns the recorded response.
func do(handler http.Handler, method, target string, header map[string]string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, target, nil)
	for k, v := range header {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}

// TestStaticStatuses checks every status the static file service sends
// (workspace DR-0020): each outcome gets the precise code.
func TestStaticStatuses(t *testing.T) {
	site := staticSite(t)
	tests := []struct {
		name   string
		method string
		path   string
		header map[string]string
		status int
		allow  string
	}{
		{"file", "GET", "/file.txt", nil, 200, ""},
		{"file, HEAD", "HEAD", "/file.txt", nil, 200, ""},
		{"no such file", "GET", "/missing.txt", nil, 404, ""},
		{"directory without a slash", "GET", "/dir", nil, 301, ""},
		{"dot path", "GET", "/.git/config", nil, 403, ""},
		{"dot directory", "GET", "/.git/", nil, 403, ""},
		{"dot path, OPTIONS", "OPTIONS", "/.git/config", nil, 403, ""},
		{"POST", "POST", "/file.txt", nil, 405, "GET, HEAD, OPTIONS"},
		{"PUT", "PUT", "/file.txt", nil, 405, "GET, HEAD, OPTIONS"},
		{"DELETE", "DELETE", "/file.txt", nil, 405, "GET, HEAD, OPTIONS"},
		{"PATCH", "PATCH", "/file.txt", nil, 405, "GET, HEAD, OPTIONS"},
		{"OPTIONS", "OPTIONS", "/file.txt", nil, 204, "GET, HEAD, OPTIONS"},
		{"OPTIONS, preflight", "OPTIONS", "/file.txt", map[string]string{"Origin": "https://example.org"}, 204, "GET, HEAD, OPTIONS"},
		{"not modified", "GET", "/file.txt", map[string]string{"If-Modified-Since": time.Now().Add(time.Hour).UTC().Format(http.TimeFormat)}, 304, ""},
		{"range not satisfiable", "GET", "/file.txt", map[string]string{"Range": "bytes=999-1000"}, 416, ""},
	}
	for _, tt := range tests {
		rec := do(site, tt.method, tt.path, tt.header)
		if rec.Code != tt.status {
			t.Errorf("%s: expected status %d, got %d", tt.name, tt.status, rec.Code)
			continue
		}
		if got := rec.Header().Get("Allow"); got != tt.allow {
			t.Errorf("%s: expected Allow %q, got %q", tt.name, tt.allow, got)
		}
		if tt.status == 204 && rec.Body.Len() != 0 {
			t.Errorf("%s: expected no body for 204, got %q", tt.name, rec.Body.String())
		}
	}
	// A preflight is answered with the CORS headers for the origin.
	rec := do(site, "OPTIONS", "/file.txt", map[string]string{"Origin": "https://example.org"})
	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "https://example.org" {
		t.Errorf("expected the preflight to name the origin, got %q", got)
	}
}

// errorBody decodes the DR-0020 machine-readable error body.
type errorBody struct {
	Error struct {
		Status  int    `json:"status"`
		Outcome string `json:"outcome"`
		Message string `json:"message"`
	} `json:"error"`
}

// TestErrorBodies checks an error the service makes itself is a plain page for
// a person and the DR-0020 JSON object for a client that asks for JSON, with
// the same status, and never carries more than a short message.
func TestErrorBodies(t *testing.T) {
	site := staticSite(t)
	tests := []struct {
		name    string
		method  string
		path    string
		accept  string
		status  int
		outcome string
	}{
		{"405", "POST", "/file.txt", "application/json", 405, "invalid"},
		{"403", "GET", "/.git/config", "application/json", 403, "forbidden"},
		{"403, with a quality value", "GET", "/.git/config", "application/json;q=0.9, text/plain", 403, "forbidden"},
	}
	for _, tt := range tests {
		rec := do(site, tt.method, tt.path, map[string]string{"Accept": tt.accept})
		if rec.Code != tt.status {
			t.Errorf("%s: expected status %d, got %d", tt.name, tt.status, rec.Code)
		}
		if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
			t.Errorf("%s: expected a JSON content type, got %q", tt.name, ct)
		}
		var body errorBody
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Errorf("%s: expected a JSON body, got %q: %v", tt.name, rec.Body.String(), err)
			continue
		}
		if body.Error.Status != tt.status || body.Error.Outcome != tt.outcome || body.Error.Message == "" {
			t.Errorf("%s: expected status %d outcome %q and a message, got %+v", tt.name, tt.status, tt.outcome, body.Error)
		}
	}
	// A person's browser asks for HTML: it gets a plain page.
	rec := do(site, "POST", "/file.txt", map[string]string{"Accept": "text/html,application/json;q=0.9,*/*;q=0.8"})
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/plain") {
		t.Errorf("expected a plain page for a browser, got %q", ct)
	}
	if rec.Code != 405 {
		t.Errorf("expected 405, got %d", rec.Code)
	}
}

// TestStatusOutcomes pins the outcome name DR-0020 gives each status.
func TestStatusOutcomes(t *testing.T) {
	tests := map[int]string{
		400: "invalid", 401: "unauthenticated", 403: "forbidden", 404: "not_found",
		405: "invalid", 406: "invalid", 409: "conflict", 413: "too_large", 415: "invalid",
		422: "invalid", 429: "unavailable", 500: "internal", 502: "unavailable",
		503: "unavailable", 504: "unavailable",
	}
	for status, want := range tests {
		if got := statusOutcome(status); got != want {
			t.Errorf("expected status %d to be %q, got %q", status, want, got)
		}
	}
}

// TestAccessStatuses checks a protected route answers 401 with the scheme in
// WWW-Authenticate and is never cached, and lets a good login through.
func TestAccessStatuses(t *testing.T) {
	a := &Access{AuthType: "basic", Encryption: "argon2id", AuthName: "test", Routes: []string{"/private/"}}
	if !a.UpdateAccess("alice", "secret") {
		t.Fatal("could not add a user")
	}
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, "ok") })
	for name, handler := range map[string]http.Handler{"Handler": a.Handler(next), "AccessHandler": AccessHandler(next, a)} {
		basic := func(user, pass string) *http.Request {
			r := httptest.NewRequest("GET", "/private/x", nil)
			r.SetBasicAuth(user, pass)
			return r
		}
		tests := []struct {
			name   string
			req    *http.Request
			status int
		}{
			{"no credentials", httptest.NewRequest("GET", "/private/x", nil), 401},
			{"wrong password", basic("alice", "wrong"), 401},
			{"unknown user", basic("bob", "secret"), 401},
			{"good login", basic("alice", "secret"), 200},
			{"outside the route", httptest.NewRequest("GET", "/public/x", nil), 200},
		}
		for _, tt := range tests {
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, tt.req)
			if rec.Code != tt.status {
				t.Errorf("%s, %s: expected %d, got %d", name, tt.name, tt.status, rec.Code)
				continue
			}
			if tt.status == 401 {
				if got := rec.Header().Get("WWW-Authenticate"); !strings.HasPrefix(got, "Basic realm=") {
					t.Errorf("%s, %s: expected WWW-Authenticate, got %q", name, tt.name, got)
				}
				if got := rec.Header().Get("Cache-Control"); got != "no-store" {
					t.Errorf("%s, %s: expected Cache-Control no-store, got %q", name, tt.name, got)
				}
			}
		}
		// JSON for a client that asks for it.
		req := httptest.NewRequest("GET", "/private/x", nil)
		req.Header.Set("Accept", "application/json")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		var body errorBody
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || body.Error.Status != 401 || body.Error.Outcome != "unauthenticated" {
			t.Errorf("%s: expected a JSON 401 body, got %q (%v)", name, rec.Body.String(), err)
		}
	}
}

// proxyTo returns a handler that proxies /api/ to target.
func proxyTo(t *testing.T, target string) (http.Handler, *ReverseProxyTarget) {
	t.Helper()
	rps := NewReverseProxyService()
	if err := rps.AddReverseProxyRoute("/api/", target); err != nil {
		t.Fatal(err)
	}
	route, _ := rps.Route("/api/")
	return rps.ReverseProxyRouter(http.NotFoundHandler()), route
}

// TestProxyStatuses checks the reverse proxy tells apart a backend that cannot
// be reached (503), one that timed out (504) and one that answered badly (502),
// and passes a backend's own status through untouched.
func TestProxyStatuses(t *testing.T) {
	// A backend that answers with its own statuses.
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/teapot":
			w.WriteHeader(http.StatusTeapot)
		case "/boom":
			http.Error(w, "backend bug", 500)
		default:
			fmt.Fprint(w, "ok")
		}
	}))
	defer backend.Close()
	handler, _ := proxyTo(t, backend.URL)
	for path, want := range map[string]int{"/api/x": 200, "/api/teapot": 418, "/api/boom": 500} {
		if rec := do(handler, "GET", path, nil); rec.Code != want {
			t.Errorf("backend %s: expected %d passed through, got %d", path, want, rec.Code)
		}
	}

	// A backend nobody is listening on: 503.
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Skip("cannot listen:", err)
	}
	dead := l.Addr().String()
	l.Close()
	handler, _ = proxyTo(t, "http://"+dead)
	if rec := do(handler, "GET", "/api/x", nil); rec.Code != 503 {
		t.Errorf("unreachable backend: expected 503, got %d", rec.Code)
	}
	rec := do(handler, "GET", "/api/x", map[string]string{"Accept": "application/json"})
	var body errorBody
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || body.Error.Status != 503 || body.Error.Outcome != "unavailable" {
		t.Errorf("unreachable backend: expected a JSON 503 body, got %q (%v)", rec.Body.String(), err)
	}

	// A backend that answers with something that is not HTTP: 502.
	garbage, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Skip("cannot listen:", err)
	}
	defer garbage.Close()
	go func() {
		for {
			c, err := garbage.Accept()
			if err != nil {
				return
			}
			buf := make([]byte, 4096)
			c.Read(buf)
			c.Write([]byte("this is not HTTP\r\n\r\n"))
			c.Close()
		}
	}()
	handler, _ = proxyTo(t, "http://"+garbage.Addr().String())
	if rec := do(handler, "GET", "/api/x", nil); rec.Code != 502 {
		t.Errorf("backend that is not HTTP: expected 502, got %d", rec.Code)
	}

	// A backend that timed out: 504. The error is handed to the proxy's error
	// handler directly, since a real timeout needs a client deadline.
	_, route := proxyTo(t, backend.URL)
	req := httptest.NewRequest("GET", "/api/x", nil)
	rec = httptest.NewRecorder()
	route.Proxy.ErrorHandler(rec, req, fmt.Errorf("backend: %w", context.DeadlineExceeded))
	if rec.Code != 504 {
		t.Errorf("timed out backend: expected 504, got %d", rec.Code)
	}
	// A client that went away is not a failure to report to anyone.
	rec = httptest.NewRecorder()
	route.Proxy.ErrorHandler(rec, req, context.Canceled)
	if rec.Body.Len() != 0 {
		t.Errorf("client gone: expected nothing written, got %q", rec.Body.String())
	}
}

// TestJSONResponseInternalError checks a response that cannot be encoded is a
// 500, and says so as JSON to a client that asks for it.
func TestJSONResponseInternalError(t *testing.T) {
	req := httptest.NewRequest("GET", "/x", nil)
	rec := httptest.NewRecorder()
	jsonResponse(rec, req, make(chan int))
	if rec.Code != 500 {
		t.Errorf("expected 500, got %d", rec.Code)
	}
	req.Header.Set("Accept", "application/json")
	rec = httptest.NewRecorder()
	jsonResponse(rec, req, make(chan int))
	var body errorBody
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || body.Error.Status != 500 || body.Error.Outcome != "internal" {
		t.Errorf("expected a JSON 500 body, got %q (%v)", rec.Body.String(), err)
	}
	if strings.Contains(rec.Body.String(), "chan") {
		t.Errorf("expected the internal detail to stay out of the body, got %q", rec.Body.String())
	}
	rec = httptest.NewRecorder()
	jsonResponse(rec, req, map[string]string{"a": "b"})
	if rec.Code != 200 {
		t.Errorf("expected 200 for a good value, got %d", rec.Code)
	}
}

// TestRedirectAndCORSStatuses checks a configured redirect is a 301 with its
// Location and a CORS preflight is a 204 with no body.
func TestRedirectAndCORSStatuses(t *testing.T) {
	svc, err := MakeRedirectService(map[string]string{"/old/": "/new/"})
	if err != nil {
		t.Fatal(err)
	}
	handler := svc.RedirectRouter(http.NotFoundHandler())
	rec := do(handler, "GET", "/old/page", nil)
	if rec.Code != 301 || rec.Header().Get("Location") != "/new/page" {
		t.Errorf("expected 301 to /new/page, got %d %q", rec.Code, rec.Header().Get("Location"))
	}
	if rec := do(handler, "GET", "/elsewhere", nil); rec.Code != 404 {
		t.Errorf("expected an unmatched path to reach the next handler (404), got %d", rec.Code)
	}

	cors := &CORSPolicy{Origin: "https://example.org", Options: []string{"GET"}}
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, "ok") })
	rec = do(cors.Handler(next), "OPTIONS", "/x", nil)
	if rec.Code != 204 || rec.Body.Len() != 0 {
		t.Errorf("expected a preflight to be 204 with no body, got %d %q", rec.Code, rec.Body.String())
	}
	if rec := do(cors.Handler(next), "GET", "/x", nil); rec.Code != 200 {
		t.Errorf("expected 200, got %d", rec.Code)
	}
}
