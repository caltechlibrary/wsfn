package wsfn

import (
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

// TestCORSMatchOrigin checks which request origins a policy allows. The
// Access-Control-Allow-Origin header holds one origin, "*" or "null" (Fetch
// Standard, 3.3.4), so the server does the matching and echoes the origin that
// matched; a wildcard host is a server feature, not part of the header.
func TestCORSMatchOrigin(t *testing.T) {
	tests := []struct {
		name    string
		origins []string
		origin  string
		want    bool
	}{
		// exact origins: scheme, host and port all have to match
		{"exact", []string{"https://app.example.org"}, "https://app.example.org", true},
		{"exact, host in another case", []string{"https://app.example.org"}, "https://APP.Example.org", true},
		{"exact, another scheme", []string{"https://app.example.org"}, "http://app.example.org", false},
		{"exact, another host", []string{"https://app.example.org"}, "https://other.example.org", false},
		{"exact, a port the entry lacks", []string{"https://app.example.org"}, "https://app.example.org:8443", false},
		{"exact, with a port", []string{"http://localhost:3000"}, "http://localhost:3000", true},
		{"exact, another port", []string{"http://localhost:3000"}, "http://localhost:3001", false},
		{"second of several", []string{"https://a.example.org", "https://b.example.org"}, "https://b.example.org", true},
		{"none of several", []string{"https://a.example.org", "https://b.example.org"}, "https://c.example.org", false},
		// what is not an origin is never matched
		{"empty", []string{"https://app.example.org"}, "", false},
		{"null", []string{"https://app.example.org"}, "null", false},
		{"trailing slash", []string{"https://app.example.org"}, "https://app.example.org/", false},
		{"with a path", []string{"https://app.example.org"}, "https://app.example.org/x", false},
		{"with user information", []string{"https://app.example.org"}, "https://user@app.example.org", false},
		{"with a query", []string{"https://app.example.org"}, "https://app.example.org?x=1", false},
		{"not http", []string{"https://app.example.org"}, "ftp://app.example.org", false},
		// wildcard hosts: the whole leftmost label, one or more labels deep
		{"wildcard, one label", []string{"https://*.caltech.edu"}, "https://library.caltech.edu", true},
		{"wildcard, several labels", []string{"https://*.caltech.edu"}, "https://apps.library.caltech.edu", true},
		{"wildcard is not the domain itself", []string{"https://*.caltech.edu"}, "https://caltech.edu", false},
		{"wildcard, no dot boundary", []string{"https://*.caltech.edu"}, "https://evilcaltech.edu", false},
		{"wildcard, domain as a prefix", []string{"https://*.caltech.edu"}, "https://caltech.edu.evil.com", false},
		{"wildcard, domain in the middle", []string{"https://*.caltech.edu"}, "https://x.caltech.edu.evil.com", false},
		{"wildcard, another scheme", []string{"https://*.caltech.edu"}, "http://apps.caltech.edu", false},
		{"wildcard, a port the entry lacks", []string{"https://*.caltech.edu"}, "https://apps.caltech.edu:8443", false},
		{"wildcard with a port", []string{"https://*.caltech.edu:8443"}, "https://apps.caltech.edu:8443", true},
		{"wildcard with a port, no port sent", []string{"https://*.caltech.edu:8443"}, "https://apps.caltech.edu", false},
		{"wildcard, empty label", []string{"https://*.caltech.edu"}, "https://.caltech.edu", false},
		{"wildcard, empty label inside", []string{"https://*.caltech.edu"}, "https://a..caltech.edu", false},
		{"wildcard, trailing dot", []string{"https://*.caltech.edu"}, "https://apps.caltech.edu.", false},
		{"wildcard beside an exact entry", []string{"https://caltech.edu", "https://*.caltech.edu"}, "https://caltech.edu", true},
		// any origin
		{"any", []string{"*"}, "https://anything.example", true},
		{"any, among others", []string{"https://a.example.org", "*"}, "https://anything.example", true},
	}
	for _, tt := range tests {
		policy := &CORSPolicy{Origins: tt.origins}
		if got := policy.MatchOrigin(tt.origin); got != tt.want {
			t.Errorf("%s: MatchOrigin(%q) with %v expected %t, got %t", tt.name, tt.origin, tt.origins, tt.want, got)
		}
	}
	// the single-origin setting is one more entry
	policy := &CORSPolicy{Origin: "https://app.example.org", Origins: []string{"https://b.example.org"}}
	if !policy.MatchOrigin("https://app.example.org") || !policy.MatchOrigin("https://b.example.org") {
		t.Errorf("expected Origin and Origins to both be allowed")
	}
}

// TestCORSValidate checks a policy that cannot work is refused when the
// configuration is loaded (exit 78), not discovered by a browser.
func TestCORSValidate(t *testing.T) {
	tests := []struct {
		name   string
		policy *CORSPolicy
		valid  bool
	}{
		{"one origin", &CORSPolicy{Origin: "https://app.example.org"}, true},
		{"several origins", &CORSPolicy{Origins: []string{"https://a.example.org", "http://localhost:3000"}}, true},
		{"wildcard host", &CORSPolicy{Origins: []string{"https://*.caltech.edu"}}, true},
		{"any origin", &CORSPolicy{Origins: []string{"*"}}, true},
		{"everything set", &CORSPolicy{Origins: []string{"https://a.example.org"}, Methods: []string{"GET", "POST"}, Headers: []string{"Authorization", "Content-Type"}, ExposedHeaders: []string{"Content-Location"}, AllowCredentials: true, MaxAge: 600}, true},
		{"methods under the old name", &CORSPolicy{Origin: "https://a.example.org", Options: []string{"GET"}}, true},
		// no origin at all
		{"no origin", &CORSPolicy{}, false},
		{"only an empty entry", &CORSPolicy{Origins: []string{""}}, false},
		// entries that are not origins
		{"no scheme", &CORSPolicy{Origins: []string{"app.example.org"}}, false},
		{"scheme-less wildcard", &CORSPolicy{Origins: []string{"*.caltech.edu"}}, false},
		{"not http", &CORSPolicy{Origins: []string{"ftp://app.example.org"}}, false},
		{"with a path", &CORSPolicy{Origins: []string{"https://app.example.org/x"}}, false},
		{"with a trailing slash", &CORSPolicy{Origins: []string{"https://app.example.org/"}}, false},
		{"null", &CORSPolicy{Origins: []string{"null"}}, false},
		// wildcard hosts that are too loose or not understood
		{"wildcard not leftmost", &CORSPolicy{Origins: []string{"https://a.*.caltech.edu"}}, false},
		{"wildcard inside a label", &CORSPolicy{Origins: []string{"https://*caltech.edu"}}, false},
		{"two wildcards", &CORSPolicy{Origins: []string{"https://*.*.edu"}}, false},
		{"wildcard over a top-level domain", &CORSPolicy{Origins: []string{"https://*.edu"}}, false},
		{"bare wildcard host", &CORSPolicy{Origins: []string{"https://*"}}, false},
		// credentials need named origins, headers and methods (Fetch Standard, 3.3.5)
		{"credentials with any origin", &CORSPolicy{Origins: []string{"*"}, AllowCredentials: true}, false},
		{"credentials with any header", &CORSPolicy{Origin: "https://a.example.org", Headers: []string{"*"}, AllowCredentials: true}, false},
		{"credentials with any method", &CORSPolicy{Origin: "https://a.example.org", Methods: []string{"*"}, AllowCredentials: true}, false},
		{"credentials with any exposed header", &CORSPolicy{Origin: "https://a.example.org", ExposedHeaders: []string{"*"}, AllowCredentials: true}, false},
		{"any header without credentials", &CORSPolicy{Origin: "https://a.example.org", Headers: []string{"*"}}, true},
		// values that would break a header line
		{"method with a space", &CORSPolicy{Origin: "https://a.example.org", Methods: []string{"GET POST"}}, false},
		{"header with a comma", &CORSPolicy{Origin: "https://a.example.org", Headers: []string{"A,B"}}, false},
		{"header with a newline", &CORSPolicy{Origin: "https://a.example.org", ExposedHeaders: []string{"A\r\nB: c"}}, false},
		{"empty header name", &CORSPolicy{Origin: "https://a.example.org", Headers: []string{""}}, false},
		{"negative max age", &CORSPolicy{Origin: "https://a.example.org", MaxAge: -1}, false},
	}
	for _, tt := range tests {
		err := tt.policy.Validate()
		if (err == nil) != tt.valid {
			t.Errorf("%s: expected valid=%t, got %v", tt.name, tt.valid, err)
			continue
		}
		if err != nil && ExitCode(err) != 78 {
			t.Errorf("%s: expected exit class config (78), got %d", tt.name, ExitCode(err))
		}
	}
}

// corsRequest sends one request through handler with the given headers.
func corsRequest(handler http.Handler, method, target string, header map[string]string) *httptest.ResponseRecorder {
	return do(handler, method, target, header)
}

// vary returns the values of every Vary header of a response, lower case.
func vary(rec *httptest.ResponseRecorder) []string {
	var values []string
	for _, v := range rec.Header().Values("Vary") {
		for _, part := range strings.Split(v, ",") {
			values = append(values, strings.ToLower(strings.TrimSpace(part)))
		}
	}
	return values
}

// has reports whether list contains s.
func has(list []string, s string) bool {
	for _, item := range list {
		if item == s {
			return true
		}
	}
	return false
}

// TestCORSHandler checks the headers an actual (not preflight) request gets.
func TestCORSHandler(t *testing.T) {
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, "ok") })
	const appOrigin = "https://app.example.org"

	// A named origin is echoed when it matches, and Origin is in Vary because
	// the answer depends on it.
	h := (&CORSPolicy{Origins: []string{appOrigin, "https://*.caltech.edu"}, ExposedHeaders: []string{"Content-Location", "X-Request-ID"}}).Handler(next)
	rec := corsRequest(h, "GET", "/x", map[string]string{"Origin": appOrigin})
	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != appOrigin {
		t.Errorf("allowed origin: expected %q, got %q", appOrigin, got)
	}
	if got := rec.Header().Get("Access-Control-Expose-Headers"); got != "Content-Location, X-Request-ID" {
		t.Errorf("allowed origin: expected the exposed headers, got %q", got)
	}
	if !has(vary(rec), "origin") {
		t.Errorf("allowed origin: expected Vary: Origin, got %v", rec.Header().Values("Vary"))
	}
	if rec.Code != 200 || rec.Body.String() != "ok" {
		t.Errorf("allowed origin: expected the request to reach the handler, got %d %q", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Access-Control-Allow-Credentials"); got != "" {
		t.Errorf("expected no credentials header unless configured, got %q", got)
	}

	// A host that matches a wildcard is echoed as itself, never as the pattern.
	rec = corsRequest(h, "GET", "/x", map[string]string{"Origin": "https://apps.library.caltech.edu"})
	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "https://apps.library.caltech.edu" {
		t.Errorf("wildcard match: expected the origin echoed, got %q", got)
	}

	// An origin that does not match gets no CORS headers; the request is still
	// answered (the browser enforces), and Vary says the answer depends on Origin.
	for _, origin := range []string{"https://evil.example", "https://evilcaltech.edu", "null"} {
		rec = corsRequest(h, "GET", "/x", map[string]string{"Origin": origin})
		for _, name := range []string{"Access-Control-Allow-Origin", "Access-Control-Expose-Headers", "Access-Control-Allow-Credentials"} {
			if got := rec.Header().Get(name); got != "" {
				t.Errorf("origin %q: expected no %s, got %q", origin, name, got)
			}
		}
		if rec.Code != 200 || !has(vary(rec), "origin") {
			t.Errorf("origin %q: expected 200 and Vary: Origin, got %d %v", origin, rec.Code, rec.Header().Values("Vary"))
		}
	}

	// No Origin header: not a CORS request, nothing added, but still Vary.
	rec = corsRequest(h, "GET", "/x", nil)
	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "" {
		t.Errorf("no Origin: expected no allow-origin, got %q", got)
	}
	if !has(vary(rec), "origin") {
		t.Errorf("no Origin: expected Vary: Origin so a cache keeps the answers apart, got %v", rec.Header().Values("Vary"))
	}

	// Two Origin headers are not an origin.
	req := httptest.NewRequest("GET", "/x", nil)
	req.Header.Add("Origin", appOrigin)
	req.Header.Add("Origin", "https://evil.example")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "" {
		t.Errorf("two Origin headers: expected nothing allowed, got %q", got)
	}

	// Credentials are announced only to an origin that was allowed.
	hc := (&CORSPolicy{Origin: appOrigin, AllowCredentials: true}).Handler(next)
	rec = corsRequest(hc, "GET", "/x", map[string]string{"Origin": appOrigin})
	if got := rec.Header().Get("Access-Control-Allow-Credentials"); got != "true" {
		t.Errorf("credentials: expected true, got %q", got)
	}
	rec = corsRequest(hc, "GET", "/x", map[string]string{"Origin": "https://evil.example"})
	if got := rec.Header().Get("Access-Control-Allow-Credentials"); got != "" {
		t.Errorf("credentials: expected none for an origin not allowed, got %q", got)
	}

	// Any origin: "*", sent whatever the request, and no Vary: Origin needed.
	ha := (&CORSPolicy{Origins: []string{"*"}}).Handler(next)
	for _, header := range []map[string]string{nil, {"Origin": "https://anything.example"}, {"Origin": "null"}} {
		rec = corsRequest(ha, "GET", "/x", header)
		if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "*" {
			t.Errorf("any origin with %v: expected *, got %q", header, got)
		}
		if has(vary(rec), "origin") {
			t.Errorf("any origin: expected no Vary: Origin, got %v", rec.Header().Values("Vary"))
		}
	}

	// A nil policy passes straight through.
	var none *CORSPolicy
	rec = corsRequest(none.Handler(next), "GET", "/x", map[string]string{"Origin": appOrigin})
	if rec.Header().Get("Access-Control-Allow-Origin") != "" || rec.Body.String() != "ok" {
		t.Errorf("nil policy: expected pass through, got %v %q", rec.Header(), rec.Body.String())
	}
}

// TestCORSPreflight checks the answer to a CORS preflight: an OPTIONS request
// with an Origin and an Access-Control-Request-Method. It is answered here and
// never reaches the handler behind, and succeeds with 204 (Fetch Standard 3.3.3:
// any ok status).
func TestCORSPreflight(t *testing.T) {
	reached := false
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { reached = true; fmt.Fprint(w, "ok") })
	const appOrigin = "https://app.example.org"
	preflight := func(origin string) map[string]string {
		return map[string]string{"Origin": origin, "Access-Control-Request-Method": "PUT", "Access-Control-Request-Headers": "authorization"}
	}

	policy := &CORSPolicy{Origin: appOrigin, Methods: []string{"GET", "PUT"}, Headers: []string{"Authorization", "Content-Type"}, MaxAge: 600}
	rec := corsRequest(policy.Handler(next), "OPTIONS", "/x", preflight(appOrigin))
	if rec.Code != 204 || rec.Body.Len() != 0 || reached {
		t.Errorf("preflight: expected 204 without reaching the handler, got %d %q reached=%t", rec.Code, rec.Body.String(), reached)
	}
	for name, want := range map[string]string{
		"Access-Control-Allow-Origin":  appOrigin,
		"Access-Control-Allow-Methods": "GET, PUT",
		"Access-Control-Allow-Headers": "Authorization, Content-Type",
		"Access-Control-Max-Age":       "600",
	} {
		if got := rec.Header().Get(name); got != want {
			t.Errorf("preflight: expected %s %q, got %q", name, want, got)
		}
	}
	for _, name := range []string{"origin", "access-control-request-method", "access-control-request-headers"} {
		if !has(vary(rec), name) {
			t.Errorf("preflight: expected Vary to include %s, got %v", name, rec.Header().Values("Vary"))
		}
	}

	// Defaults when the policy names no methods, headers or age.
	reached = false
	rec = corsRequest((&CORSPolicy{Origin: appOrigin}).Handler(next), "OPTIONS", "/x", preflight(appOrigin))
	if got := rec.Header().Get("Access-Control-Allow-Methods"); got != "GET, HEAD, OPTIONS" {
		t.Errorf("preflight: expected the default methods, got %q", got)
	}
	if got := rec.Header().Get("Access-Control-Allow-Headers"); !strings.Contains(got, "Authorization") || !strings.Contains(got, "Content-Type") {
		t.Errorf("preflight: expected default headers naming Authorization (which * would not cover), got %q", got)
	}
	if got := rec.Header().Get("Access-Control-Max-Age"); got != "" {
		t.Errorf("preflight: expected no Max-Age unless set, got %q", got)
	}

	// The old name for the methods still works when Methods is empty.
	rec = corsRequest((&CORSPolicy{Origin: appOrigin, Options: []string{"GET", "DELETE"}}).Handler(next), "OPTIONS", "/x", preflight(appOrigin))
	if got := rec.Header().Get("Access-Control-Allow-Methods"); got != "GET, DELETE" {
		t.Errorf("preflight: expected Options as the methods, got %q", got)
	}
	// Methods wins when both are set.
	rec = corsRequest((&CORSPolicy{Origin: appOrigin, Methods: []string{"GET"}, Options: []string{"DELETE"}}).Handler(next), "OPTIONS", "/x", preflight(appOrigin))
	if got := rec.Header().Get("Access-Control-Allow-Methods"); got != "GET" {
		t.Errorf("preflight: expected Methods to win over Options, got %q", got)
	}

	// An origin not allowed gets a successful answer with nothing in it: the
	// browser fails the preflight because the allow-origin header is missing.
	reached = false
	rec = corsRequest(policy.Handler(next), "OPTIONS", "/x", preflight("https://evil.example"))
	if rec.Code != 204 || reached {
		t.Errorf("preflight from a stranger: expected 204 without reaching the handler, got %d reached=%t", rec.Code, reached)
	}
	for _, name := range []string{"Access-Control-Allow-Origin", "Access-Control-Allow-Methods", "Access-Control-Allow-Headers", "Access-Control-Max-Age"} {
		if got := rec.Header().Get(name); got != "" {
			t.Errorf("preflight from a stranger: expected no %s, got %q", name, got)
		}
	}

	// Credentials are announced on the preflight too, to an allowed origin.
	rec = corsRequest((&CORSPolicy{Origin: appOrigin, AllowCredentials: true}).Handler(next), "OPTIONS", "/x", preflight(appOrigin))
	if got := rec.Header().Get("Access-Control-Allow-Credentials"); got != "true" {
		t.Errorf("preflight: expected credentials true, got %q", got)
	}

	// An OPTIONS request that is not a preflight (no Access-Control-Request-Method,
	// or no Origin) is for the handler behind to answer.
	for _, header := range []map[string]string{{"Origin": appOrigin}, {"Access-Control-Request-Method": "PUT"}, nil} {
		reached = false
		corsRequest(policy.Handler(next), "OPTIONS", "/x", header)
		if !reached {
			t.Errorf("OPTIONS with %v is not a preflight: expected it to reach the handler", header)
		}
	}
}

// TestDefaultCORSPolicy checks the policy a server has when none is
// configured: any origin may read a GET, as the documentation has always said.
func TestDefaultCORSPolicy(t *testing.T) {
	policy := DefaultCORSPolicy()
	if err := policy.Validate(); err != nil {
		t.Fatal(err)
	}
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, "ok") })
	rec := corsRequest(policy.Handler(next), "GET", "/x", map[string]string{"Origin": "https://anything.example"})
	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "*" {
		t.Errorf("expected *, got %q", got)
	}
	rec = corsRequest(policy.Handler(next), "OPTIONS", "/x", map[string]string{"Origin": "https://anything.example", "Access-Control-Request-Method": "GET"})
	if got := rec.Header().Get("Access-Control-Allow-Methods"); got != "GET, HEAD, OPTIONS" {
		t.Errorf("expected the static methods, got %q", got)
	}
}

// TestCORSExposesContentLocation checks Content-Location is exposed to every
// origin that is allowed, whatever the policy lists: a Markdown Web client in
// a browser needs it to know which file a folder address stands for, and a
// cross-origin page cannot read it otherwise (verified in Chrome, Firefox and
// Safari with browsercheck_test.go).
func TestCORSExposesContentLocation(t *testing.T) {
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, "ok") })
	const appOrigin = "https://app.example.org"
	tests := []struct {
		name    string
		policy  *CORSPolicy
		origin  string
		exposed string
	}{
		{"default policy", DefaultCORSPolicy(), "https://anything.example", "Content-Location"},
		{"named origin, nothing listed", &CORSPolicy{Origin: appOrigin}, appOrigin, "Content-Location"},
		{"wildcard host, nothing listed", &CORSPolicy{Origins: []string{"https://*.caltech.edu"}}, "https://apps.caltech.edu", "Content-Location"},
		{"other headers listed", &CORSPolicy{Origin: appOrigin, ExposedHeaders: []string{"X-Request-ID"}}, appOrigin, "Content-Location, X-Request-ID"},
		{"listed again, not repeated", &CORSPolicy{Origin: appOrigin, ExposedHeaders: []string{"content-location", "X-Request-ID"}}, appOrigin, "Content-Location, X-Request-ID"},
	}
	for _, tt := range tests {
		rec := corsRequest(tt.policy.Handler(next), "GET", "/x", map[string]string{"Origin": tt.origin})
		if got := rec.Header().Get("Access-Control-Expose-Headers"); got != tt.exposed {
			t.Errorf("%s: expected Expose-Headers %q, got %q", tt.name, tt.exposed, got)
		}
	}
	// An origin that is not allowed learns nothing.
	rec := corsRequest((&CORSPolicy{Origin: appOrigin}).Handler(next), "GET", "/x", map[string]string{"Origin": "https://evil.example"})
	if got := rec.Header().Get("Access-Control-Expose-Headers"); got != "" {
		t.Errorf("expected nothing exposed to an origin not allowed, got %q", got)
	}
}

// TestCORSConfigFiles checks the settings load from TOML and JSON under the
// names the documentation uses, are refused when wrong, and survive a dump.
func TestCORSConfigFiles(t *testing.T) {
	dir := t.TempDir()
	toml := writeTemp(t, dir, "c.toml", `htdocs = "`+dir+`"
[cors]
origins = ["https://app.example.org", "https://*.caltech.edu"]
methods = ["GET", "POST"]
headers = ["Authorization"]
exposed_headers = ["Content-Location"]
allow_credentials = true
max_age = 600
`)
	ws, err := LoadWebService(toml)
	if err != nil {
		t.Fatal(err)
	}
	want := &CORSPolicy{
		Origins: []string{"https://app.example.org", "https://*.caltech.edu"}, Methods: []string{"GET", "POST"},
		Headers: []string{"Authorization"}, ExposedHeaders: []string{"Content-Location"}, AllowCredentials: true, MaxAge: 600,
	}
	if fmt.Sprint(ws.CORS) != fmt.Sprint(want) {
		t.Errorf("TOML: expected %+v, got %+v", want, ws.CORS)
	}

	json := writeTemp(t, dir, "c.json", `{"htdocs": "`+dir+`", "cors": {"origin": "https://app.example.org", "origins": ["https://b.example.org"], "methods": ["GET"], "max_age": 5}}`)
	ws, err = LoadWebService(json)
	if err != nil {
		t.Fatal(err)
	}
	if ws.CORS.Origin != "https://app.example.org" || len(ws.CORS.Origins) != 1 || ws.CORS.Methods[0] != "GET" || ws.CORS.MaxAge != 5 {
		t.Errorf("JSON: unexpected policy %+v", ws.CORS)
	}

	// A policy that cannot work stops the load, naming the file, as a config error.
	for name, body := range map[string]string{
		"no origin":          "[cors]\nmethods = [\"GET\"]\n",
		"credentials and *":  "[cors]\norigins = [\"*\"]\nallow_credentials = true\n",
		"loose wildcard":     "[cors]\norigins = [\"https://*.edu\"]\n",
		"origin with a path": "[cors]\norigin = \"https://app.example.org/x\"\n",
	} {
		p := writeTemp(t, dir, "bad.toml", "htdocs = \""+dir+"\"\n"+body)
		_, err := LoadWebService(p)
		if err == nil || ExitCode(err) != 78 || !strings.Contains(err.Error(), "bad.toml") {
			t.Errorf("%s: expected a config error naming the file, got %v", name, err)
		}
	}

	// A dump and a load keep every setting.
	ws, _ = LoadWebService(toml)
	out := filepath.Join(dir, "out.toml")
	if err := ws.DumpWebService(out); err != nil {
		t.Fatal(err)
	}
	again, err := LoadWebService(out)
	if err != nil || fmt.Sprint(again.CORS) != fmt.Sprint(want) {
		t.Errorf("round trip: expected %+v, got %+v (%v)", want, again.CORS, err)
	}
	outJSON := filepath.Join(dir, "out.json")
	if err := ws.DumpWebService(outJSON); err != nil {
		t.Fatal(err)
	}
	again, err = LoadWebService(outJSON)
	if err != nil || fmt.Sprint(again.CORS) != fmt.Sprint(want) {
		t.Errorf("JSON round trip: expected %+v, got %+v (%v)", want, again.CORS, err)
	}
}

// runServer starts ws on a free port and returns its base URL.
func runServer(t *testing.T, ws *WebService) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Skip("cannot listen:", err)
	}
	_, port, _ := net.SplitHostPort(l.Addr().String())
	l.Close()
	ws.Http = &Service{Scheme: "http", Host: "127.0.0.1", Port: port}
	go ws.Run()
	base := "http://127.0.0.1:" + port
	for i := 0; i < 60; i++ {
		if resp, err := http.Get(base + "/index.html"); err == nil {
			resp.Body.Close()
			return base
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("server did not start")
	return ""
}

// send makes a request to a running server and returns the response.
func send(t *testing.T, method, url string, header map[string]string) *http.Response {
	t.Helper()
	req, err := http.NewRequest(method, url, nil)
	if err != nil {
		t.Fatal(err)
	}
	for k, v := range header {
		req.Header.Set(k, v)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	return resp
}

// TestRunAppliesCORS checks the running server uses the policy it was given.
// It once ignored the [cors] section and answered every origin with itself.
func TestRunAppliesCORS(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "index.html"), []byte("hi"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Configured: only the named origins, and exposed headers.
	ws := &WebService{DocRoot: root, CORS: &CORSPolicy{
		Origins: []string{"https://app.example.org", "https://*.caltech.edu"}, ExposedHeaders: []string{"Content-Location"},
	}}
	base := runServer(t, ws)
	resp := send(t, "GET", base+"/index.html", map[string]string{"Origin": "https://apps.library.caltech.edu"})
	if got := resp.Header.Get("Access-Control-Allow-Origin"); got != "https://apps.library.caltech.edu" {
		t.Errorf("configured: expected the matching origin, got %q", got)
	}
	if got := resp.Header.Get("Access-Control-Expose-Headers"); got != "Content-Location" {
		t.Errorf("configured: expected Content-Location exposed, got %q", got)
	}
	resp = send(t, "GET", base+"/index.html", map[string]string{"Origin": "https://some-other-site.example"})
	if got := resp.Header.Get("Access-Control-Allow-Origin"); got != "" {
		t.Errorf("configured: expected a stranger to get no allow-origin, got %q", got)
	}

	// Not configured: the default, any origin may read.
	base = runServer(t, &WebService{DocRoot: root})
	resp = send(t, "GET", base+"/index.html", map[string]string{"Origin": "https://some-other-site.example"})
	if got := resp.Header.Get("Access-Control-Allow-Origin"); got != "*" {
		t.Errorf("default: expected *, got %q", got)
	}

	// In front of access control: a preflight carries no credentials, so it
	// must be answered before the login is asked for, and the 401 itself must
	// carry the header or the browser cannot read it.
	a := &Access{AuthType: "basic", Encryption: "argon2id", AuthName: "test", Routes: []string{"/private/"}}
	if !a.UpdateAccess("alice", "secret") {
		t.Fatal("could not add a user")
	}
	base = runServer(t, &WebService{DocRoot: root, Access: a, CORS: &CORSPolicy{Origin: "https://app.example.org"}})
	resp = send(t, "OPTIONS", base+"/private/x", map[string]string{"Origin": "https://app.example.org", "Access-Control-Request-Method": "GET"})
	if resp.StatusCode != 204 || resp.Header.Get("Access-Control-Allow-Origin") != "https://app.example.org" {
		t.Errorf("preflight to a protected route: expected 204 with the origin, got %d %q", resp.StatusCode, resp.Header.Get("Access-Control-Allow-Origin"))
	}
	resp = send(t, "GET", base+"/private/x", map[string]string{"Origin": "https://app.example.org"})
	if resp.StatusCode != 401 || resp.Header.Get("Access-Control-Allow-Origin") != "https://app.example.org" {
		t.Errorf("protected route: expected 401 carrying the origin, got %d %q", resp.StatusCode, resp.Header.Get("Access-Control-Allow-Origin"))
	}
}

// TestRunRefusesBadCORS checks Run will not start with a policy that cannot
// work, for a program that builds the service in code and not from a file.
func TestRunRefusesBadCORS(t *testing.T) {
	ws := &WebService{DocRoot: t.TempDir(), Http: &Service{Scheme: "http", Host: "127.0.0.1", Port: "0"}, CORS: &CORSPolicy{Origins: []string{"*"}, AllowCredentials: true}}
	if got := ExitCode(ws.Run()); got != 78 {
		t.Errorf("expected 78, got %d", got)
	}
}

// TestStaticRouterSendsNoCORS checks StaticRouter no longer answers CORS
// itself: the policy is one thing, applied in one place.
func TestStaticRouterSendsNoCORS(t *testing.T) {
	rec := do(staticSite(t), "GET", "/file.txt", map[string]string{"Origin": "https://example.org"})
	for _, name := range []string{"Access-Control-Allow-Origin", "Access-Control-Allow-Methods", "Access-Control-Allow-Headers"} {
		if got := rec.Header().Get(name); got != "" {
			t.Errorf("expected StaticRouter to send no %s, got %q", name, got)
		}
	}
}
