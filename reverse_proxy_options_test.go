//
// reverse_proxy_options_test.go - Tests for per route reverse proxy options
// (issues #6 and #7): host, strip_prefix, match and suffixes.
//
// Written first and run RED, see agents/projects/wsfn/plans/reverse_proxy_route_options.md
//
// @author R. S. Doiel, <rsdoiel@caltech.edu>
//
// Copyright (c) 2026, Caltech
// All rights not granted herein are expressly reserved by Caltech
//
// Redistribution and use in source and binary forms, with or without modification, are permitted provided that the following conditions are met:
//
// 1. Redistributions of source code must retain the above copyright notice, this list of conditions and the following disclaimer.
//
// 2. Redistributions in binary form must reproduce the above copyright notice, this list of conditions and the following disclaimer in the documentation and/or other materials provided with the distribution.
//
// 3. Neither the name of the copyright holder nor the names of its contributors may be used to endorse or promote products derived from this software without specific prior written permission.
//
// THIS SOFTWARE IS PROVIDED BY THE COPYRIGHT HOLDERS AND CONTRIBUTORS "AS IS" AND ANY EXPRESS OR IMPLIED WARRANTIES, INCLUDING, BUT NOT LIMITED TO, THE IMPLIED WARRANTIES OF MERCHANTABILITY AND FITNESS FOR A PARTICULAR PURPOSE ARE DISCLAIMED. IN NO EVENT SHALL THE COPYRIGHT HOLDER OR CONTRIBUTORS BE LIABLE FOR ANY DIRECT, INDIRECT, INCIDENTAL, SPECIAL, EXEMPLARY, OR CONSEQUENTIAL DAMAGES (INCLUDING, BUT NOT LIMITED TO, PROCUREMENT OF SUBSTITUTE GOODS OR SERVICES; LOSS OF USE, DATA, OR PROFITS; OR BUSINESS INTERRUPTION) HOWEVER CAUSED AND ON ANY THEORY OF LIABILITY, WHETHER IN CONTRACT, STRICT LIABILITY, OR TORT (INCLUDING NEGLIGENCE OR OTHERWISE) ARISING IN ANY WAY OUT OF THE USE OF THIS SOFTWARE, EVEN IF ADVISED OF THE POSSIBILITY OF SUCH DAMAGE.
//

package wsfn

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// echoSeen is what the stub backend saw.
type echoSeen struct {
	Host    string
	Path    string
	RawPath string
	Query   string
	XFH     string
	Accept  string
}

// echoBackend answers every request with what it saw, as JSON, and sets a
// Link header so a test can check it passes through.
func echoBackend(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen := echoSeen{
			Host:    r.Host,
			Path:    r.URL.Path,
			RawPath: r.URL.EscapedPath(),
			Query:   r.URL.RawQuery,
			XFH:     r.Header.Get("X-Forwarded-Host"),
			Accept:  r.Header.Get("Accept"),
		}
		w.Header().Set("Link", `</search.json>; rel="alternate"`)
		w.Header().Set("X-From-Backend", "yes")
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(seen)
	}))
	t.Cleanup(srv.Close)
	return srv
}

// proxyFromTOML loads a web service config holding body (the
// [reverse_proxy] table) and returns its reverse proxy service.
func proxyFromTOML(t *testing.T, body string) (*ReverseProxyService, error) {
	t.Helper()
	cfg := "htdocs = \".\"\n\n[http]\nhost = \"localhost\"\nport = \"8000\"\n\n" + body
	f := createTempFile(t, cfg, "*.toml")
	defer removeTempFile(t, f)
	ws, err := LoadWebService(f)
	if err != nil {
		return nil, err
	}
	return ws.ReverseProxy, nil
}

func mustProxy(t *testing.T, body string) *ReverseProxyService {
	t.Helper()
	rps, err := proxyFromTOML(t, body)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if rps == nil {
		t.Fatal("no reverse proxy service")
	}
	return rps
}

// fall is the "next" handler: it marks a request that was NOT proxied.
var fall = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Fell-Through", "yes")
	http.NotFound(w, r)
})

// rpDo sends a request through the router and returns the recorder and what
// the backend saw (zero value when the request fell through).
func rpDo(t *testing.T, h http.Handler, method, target string, hdr map[string]string) (*httptest.ResponseRecorder, echoSeen) {
	t.Helper()
	req := httptest.NewRequest(method, target, nil)
	// Scheme and host in target set the client's Host.
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	var seen echoSeen
	if rr.Header().Get("X-From-Backend") == "yes" {
		if err := json.Unmarshal(rr.Body.Bytes(), &seen); err != nil {
			t.Fatalf("backend body %q: %v", rr.Body.String(), err)
		}
	}
	return rr, seen
}

func proxied(rr *httptest.ResponseRecorder) bool {
	return rr.Header().Get("X-From-Backend") == "yes"
}

func backendHost(t *testing.T, b *httptest.Server) string {
	t.Helper()
	u, err := url.Parse(b.URL)
	if err != nil {
		t.Fatal(err)
	}
	return u.Host
}

// ---------------------------------------------------------------------
// Config and parsing (plan tests 1-5)
// ---------------------------------------------------------------------

func TestReverseProxyRoute_StringFormStillLoads(t *testing.T) {
	b := echoBackend(t)
	rps := mustProxy(t, "[reverse_proxy]\n\"/api/\" = \""+b.URL+"\"\n")
	rr, seen := rpDo(t, rps.ReverseProxyRouter(fall), "GET", "http://client.example.org/api/users?x=1", nil)
	if !proxied(rr) || seen.Path != "/users" || seen.Query != "x=1" {
		t.Errorf("string form changed: proxied=%v seen=%+v", proxied(rr), seen)
	}
}

func TestReverseProxyRoute_TableFormLoadsTOML(t *testing.T) {
	b := echoBackend(t)
	rps := mustProxy(t, `[reverse_proxy."/search"]
url = "`+b.URL+`"
host = "backend"
strip_prefix = false
match = "exact"
suffixes = [".html", ".json"]
`)
	rr, seen := rpDo(t, rps.ReverseProxyRouter(fall), "GET", "http://client.example.org/search.json", nil)
	if !proxied(rr) || seen.Path != "/search.json" {
		t.Errorf("table form not applied: proxied=%v seen=%+v", proxied(rr), seen)
	}
}

func TestReverseProxyRoute_TableFormLoadsJSON(t *testing.T) {
	b := echoBackend(t)
	cfg := `{"htdocs": ".", "http": {"host": "localhost", "port": "8000"},
"reverse_proxy": {"/search": {"url": "` + b.URL + `", "host": "backend", "strip_prefix": false, "match": "exact"}}}`
	f := createTempFile(t, cfg, "*.json")
	defer removeTempFile(t, f)
	ws, err := LoadWebService(f)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	rr, seen := rpDo(t, ws.ReverseProxy.ReverseProxyRouter(fall), "GET", "http://client.example.org/search", nil)
	if !proxied(rr) || seen.Path != "/search" || seen.Host != backendHost(t, b) {
		t.Errorf("JSON table form not applied: proxied=%v seen=%+v", proxied(rr), seen)
	}
}

func TestReverseProxyRoute_TableFormRoundTrips(t *testing.T) {
	b := echoBackend(t)
	rps := mustProxy(t, `[reverse_proxy]
"/api/" = "`+b.URL+`"

[reverse_proxy."/search"]
url = "`+b.URL+`"
host = "backend"
strip_prefix = false
match = "exact"
suffixes = [".html"]
`)
	v, err := rps.MarshalTOML()
	if err != nil {
		t.Fatal(err)
	}
	m, ok := v.(map[string]interface{})
	if !ok {
		// A map[string]string cannot hold a table: that is the RED state.
		t.Fatalf("MarshalTOML returned %T, want a map that can hold a table", v)
	}
	if _, isString := m["/api/"].(string); !isString {
		t.Errorf("a plain route must still dump as a string, got %T", m["/api/"])
	}
	if _, isTable := m["/search"].(map[string]interface{}); !isTable {
		t.Errorf("an option route must dump as a table, got %T", m["/search"])
	}
}

func TestReverseProxyRoute_BadOptions(t *testing.T) {
	b := echoBackend(t)
	tests := []struct{ name, body string }{
		{"missing url", "[reverse_proxy.\"/search\"]\nhost = \"backend\"\n"},
		{"unknown key", "[reverse_proxy.\"/search\"]\nurl = \"" + b.URL + "\"\nhots = \"backend\"\n"},
		{"bad host", "[reverse_proxy.\"/search\"]\nurl = \"" + b.URL + "\"\nhost = \"both\"\n"},
		{"bad match", "[reverse_proxy.\"/search\"]\nurl = \"" + b.URL + "\"\nmatch = \"regex\"\n"},
		// The suffix cases keep strip_prefix = false (and exact) so the rule
		// under test, not another one, is what refuses the route.
		{"suffixes without exact", "[reverse_proxy.\"/search\"]\nurl = \"" + b.URL + "\"\nstrip_prefix = false\nsuffixes = [\".html\"]\n"},
		{"suffixes with the prefix stripped", "[reverse_proxy.\"/search\"]\nurl = \"" + b.URL + "\"\nmatch = \"exact\"\nsuffixes = [\".html\"]\n"},
		{"empty suffix", "[reverse_proxy.\"/search\"]\nurl = \"" + b.URL + "\"\nmatch = \"exact\"\nstrip_prefix = false\nsuffixes = [\"\"]\n"},
		{"suffix without dot", "[reverse_proxy.\"/search\"]\nurl = \"" + b.URL + "\"\nmatch = \"exact\"\nstrip_prefix = false\nsuffixes = [\"html\"]\n"},
		{"suffix of a dot alone", "[reverse_proxy.\"/search\"]\nurl = \"" + b.URL + "\"\nmatch = \"exact\"\nstrip_prefix = false\nsuffixes = [\".\"]\n"},
		{"suffix listed twice", "[reverse_proxy.\"/search\"]\nurl = \"" + b.URL + "\"\nmatch = \"exact\"\nstrip_prefix = false\nsuffixes = [\".html\", \".html\"]\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := proxyFromTOML(t, tt.body)
			if err == nil {
				t.Fatal("want an error, got none")
			}
			if !strings.Contains(err.Error(), "/search") {
				t.Errorf("error should name the route /search: %v", err)
			}
		})
	}
}

func TestReverseProxyRoute_CollisionRules(t *testing.T) {
	b := echoBackend(t)
	exact := func(p string) string {
		return "[reverse_proxy.\"" + p + "\"]\nurl = \"" + b.URL + "\"\nmatch = \"exact\"\n"
	}
	// Coexist: an exact /search and a prefix / .
	if _, err := proxyFromTOML(t, "[reverse_proxy]\n\"/\" = \""+b.URL+"\"\n\n"+exact("/search")); err != nil {
		t.Errorf("exact /search and prefix / must coexist: %v", err)
	}
	// Collide: two exact routes on one path.
	if _, err := proxyFromTOML(t, exact("/search")+"\n[reverse_proxy.\"/search \"]\nurl = \""+b.URL+"\"\nmatch = \"exact\"\n"); err == nil {
		t.Error("padding must not make a second exact route on /search")
	}
	// Collide: an exact route and a prefix route on the same path.
	if _, err := proxyFromTOML(t, "[reverse_proxy]\n\"/search/\" = \""+b.URL+"\"\n\n"+exact("/search")); err == nil {
		t.Error("exact /search and prefix /search/ share a path and must collide")
	}
	// Unchanged: overlapping prefixes still refused.
	if _, err := proxyFromTOML(t, "[reverse_proxy]\n\"/a/\" = \""+b.URL+"\"\n\"/a/b/\" = \""+b.URL+"\"\n"); err == nil {
		t.Error("overlapping prefixes must still collide")
	}
}

// TestReverseProxyRoute_CollisionIsOrderIndependent adds routes through the
// API in both orders: a config file loads its routes sorted, so only the API
// reaches the other order.
func TestReverseProxyRoute_CollisionIsOrderIndependent(t *testing.T) {
	const u = "http://127.0.0.1:1"
	exact := ReverseProxyOptions{URL: u, Match: MatchExact}
	prefix := ReverseProxyOptions{URL: u}
	tests := []struct {
		name        string
		first, next string
		fo, no      ReverseProxyOptions
	}{
		{"prefix then exact on one path", "/search/", "/search", prefix, exact},
		{"exact then prefix on one path", "/search", "/search/", exact, prefix},
		{"inner prefix then outer", "/a/b/", "/a/", prefix, prefix},
		{"outer prefix then inner", "/a/", "/a/b/", prefix, prefix},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rps := NewReverseProxyService()
			if err := rps.AddReverseProxyRouteOptions(tt.first, tt.fo); err != nil {
				t.Fatal(err)
			}
			if err := rps.AddReverseProxyRouteOptions(tt.next, tt.no); err == nil {
				t.Error("want a collision")
			}
		})
	}
}

// TestReverseProxyRoute_OptionsSurviveDumpAndLoad checks every option comes
// back from what is written to a config file, and a plain route stays a
// string. Types alone would not notice an option dropped from the dump.
func TestReverseProxyRoute_OptionsSurviveDumpAndLoad(t *testing.T) {
	const u = "http://127.0.0.1:1"
	tests := []struct {
		name string
		in   ReverseProxyOptions
		want map[string]interface{} // nil: written as the URL string
	}{
		{"plain", ReverseProxyOptions{URL: u}, nil},
		{"host backend", ReverseProxyOptions{URL: u, Host: HostBackend}, map[string]interface{}{"url": u, "host": "backend"}},
		{"keep prefix", ReverseProxyOptions{URL: u, KeepPrefix: true}, map[string]interface{}{"url": u, "strip_prefix": false}},
		{"exact", ReverseProxyOptions{URL: u, Match: MatchExact}, map[string]interface{}{"url": u, "match": "exact"}},
		{"exact with suffixes", ReverseProxyOptions{URL: u, Match: MatchExact, KeepPrefix: true, Suffixes: []string{".html", ".json"}},
			map[string]interface{}{"url": u, "match": "exact", "strip_prefix": false, "suffixes": []string{".html", ".json"}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rps := NewReverseProxyService()
			if err := rps.AddReverseProxyRouteOptions("/x", tt.in); err != nil {
				t.Fatal(err)
			}
			got := rps.routeValues()["/x"]
			if tt.want == nil {
				if s, ok := got.(string); !ok || s != u {
					t.Fatalf("a plain route must be written as %q, got %#v", u, got)
				}
			} else {
				m, ok := got.(map[string]interface{})
				if !ok || len(m) != len(tt.want) {
					t.Fatalf("written as %#v, want %#v", got, tt.want)
				}
				for k, v := range tt.want {
					if fmt.Sprint(m[k]) != fmt.Sprint(v) {
						t.Errorf("key %s = %v, want %v", k, m[k], v)
					}
				}
			}
			// What was written, read back (as the TOML and JSON decoders
			// hand it over: lists of interface{}).
			if m, ok := got.(map[string]interface{}); ok {
				if s, ok := m["suffixes"].([]string); ok {
					list := make([]interface{}, len(s))
					for i := range s {
						list[i] = s[i]
					}
					m["suffixes"] = list
				}
			}
			back, err := parseRouteValue(got)
			if err != nil {
				t.Fatal(err)
			}
			again := NewReverseProxyService()
			if err := again.AddReverseProxyRouteOptions("/x", back); err != nil {
				t.Fatal(err)
			}
			a, b := rps.routes["/x"].Options, again.routes["/x"].Options
			if a.Host != b.Host || a.KeepPrefix != b.KeepPrefix || a.Match != b.Match ||
				strings.Join(a.Suffixes, ",") != strings.Join(b.Suffixes, ",") {
				t.Errorf("round trip changed the options: %+v became %+v", a, b)
			}
			if b.Host != HostClient && b.Host != HostBackend {
				t.Errorf("host was not defaulted: %q", b.Host)
			}
		})
	}
}

// ---------------------------------------------------------------------
// #6 Host (plan tests 6-9)
// ---------------------------------------------------------------------

func TestReverseProxy_HostClientByDefault(t *testing.T) { // DEFAULT
	b := echoBackend(t)
	rps := mustProxy(t, "[reverse_proxy]\n\"/api/\" = \""+b.URL+"\"\n")
	rr, seen := rpDo(t, rps.ReverseProxyRouter(fall), "GET", "http://client.example.org:8080/api/x", nil)
	if !proxied(rr) || seen.Host != "client.example.org:8080" {
		t.Errorf("default must keep the client's Host, backend saw %q", seen.Host)
	}
	if seen.XFH != "" {
		t.Errorf("default must not add X-Forwarded-Host, backend saw %q", seen.XFH)
	}
}

func TestReverseProxy_HostBackend(t *testing.T) {
	b := echoBackend(t)
	rps := mustProxy(t, "[reverse_proxy.\"/api/\"]\nurl = \""+b.URL+"\"\nhost = \"backend\"\n")
	rr, seen := rpDo(t, rps.ReverseProxyRouter(fall), "GET", "http://client.example.org:8080/api/x", nil)
	if !proxied(rr) {
		t.Fatal("not proxied")
	}
	if seen.Host != backendHost(t, b) {
		t.Errorf("backend saw Host %q, want its own %q", seen.Host, backendHost(t, b))
	}
	if seen.XFH != "client.example.org:8080" {
		t.Errorf("X-Forwarded-Host = %q, want the client's original", seen.XFH)
	}
	if seen.Path != "/x" {
		t.Errorf("path = %q, want /x (prefix still stripped by default)", seen.Path)
	}
}

func TestReverseProxy_HostBackendIgnoresSpoofedForwarded(t *testing.T) {
	b := echoBackend(t)
	rps := mustProxy(t, "[reverse_proxy.\"/api/\"]\nurl = \""+b.URL+"\"\nhost = \"backend\"\n")
	_, seen := rpDo(t, rps.ReverseProxyRouter(fall), "GET", "http://client.example.org/api/x",
		map[string]string{"X-Forwarded-Host": "evil.example.net"})
	if seen.XFH != "client.example.org" {
		t.Errorf("X-Forwarded-Host = %q, a client supplied value must not survive", seen.XFH)
	}
}

func TestReverseProxy_HostClientKeepsClientSuppliedXFH(t *testing.T) { // DEFAULT
	// A route that does not rewrite Host leaves forwarded headers as they
	// are today (nothing changes for existing sites).
	b := echoBackend(t)
	rps := mustProxy(t, "[reverse_proxy]\n\"/api/\" = \""+b.URL+"\"\n")
	_, seen := rpDo(t, rps.ReverseProxyRouter(fall), "GET", "http://client.example.org/api/x",
		map[string]string{"X-Forwarded-Host": "upstream-proxy.example.org"})
	if seen.XFH != "upstream-proxy.example.org" {
		t.Errorf("default route changed X-Forwarded-Host to %q", seen.XFH)
	}
}

// ---------------------------------------------------------------------
// #7 keep prefix, exact paths (plan tests 10-16, 18)
// ---------------------------------------------------------------------

func TestReverseProxy_KeepPrefix(t *testing.T) {
	b := echoBackend(t)
	rps := mustProxy(t, "[reverse_proxy.\"/search/\"]\nurl = \""+b.URL+"\"\nstrip_prefix = false\n")
	rr, seen := rpDo(t, rps.ReverseProxyRouter(fall), "GET", "http://client.example.org/search/results?q=x", nil)
	if !proxied(rr) || seen.Path != "/search/results" || seen.Query != "q=x" {
		t.Errorf("kept prefix: proxied=%v seen=%+v", proxied(rr), seen)
	}
}

func TestReverseProxy_StripPrefixDefaultUnchanged(t *testing.T) { // DEFAULT
	b := echoBackend(t)
	rps := mustProxy(t, "[reverse_proxy.\"/api/\"]\nurl = \""+b.URL+"\"\nhost = \"backend\"\n")
	_, seen := rpDo(t, rps.ReverseProxyRouter(fall), "GET", "http://client.example.org/api/users", nil)
	if seen.Path != "/users" {
		t.Errorf("path = %q, want /users", seen.Path)
	}
}

func TestReverseProxy_ExactMatch(t *testing.T) {
	b := echoBackend(t)
	rps := mustProxy(t, "[reverse_proxy.\"/search\"]\nurl = \""+b.URL+"\"\nmatch = \"exact\"\nstrip_prefix = false\n")
	h := rps.ReverseProxyRouter(fall)
	rr, seen := rpDo(t, h, "GET", "http://client.example.org/search?q=x", nil)
	if !proxied(rr) || seen.Path != "/search" || seen.Query != "q=x" {
		t.Errorf("/search: proxied=%v seen=%+v", proxied(rr), seen)
	}
	for _, p := range []string{"/search/", "/searchx", "/search/x", "/Search/", "/"} {
		rr, _ := rpDo(t, h, "GET", "http://client.example.org"+p, nil)
		if proxied(rr) || rr.Header().Get("X-Fell-Through") != "yes" {
			t.Errorf("%s must fall through an exact /search route", p)
		}
	}
}

func TestReverseProxy_ExactSuffixes(t *testing.T) {
	b := echoBackend(t)
	rps := mustProxy(t, "[reverse_proxy.\"/search\"]\nurl = \""+b.URL+"\"\nmatch = \"exact\"\nstrip_prefix = false\nsuffixes = [\".html\", \".json\"]\n")
	h := rps.ReverseProxyRouter(fall)
	for _, p := range []string{"/search", "/search.html", "/search.json"} {
		rr, seen := rpDo(t, h, "GET", "http://client.example.org"+p, nil)
		if !proxied(rr) || seen.Path != p {
			t.Errorf("%s: proxied=%v seen=%+v", p, proxied(rr), seen)
		}
	}
	for _, p := range []string{"/search.xml", "/search.html/x", "/search.htm", "/searchhtml", "/search..html"} {
		rr, _ := rpDo(t, h, "GET", "http://client.example.org"+p, nil)
		if proxied(rr) {
			t.Errorf("%s must not be proxied", p)
		}
	}
}

func TestReverseProxy_KeptPrefixPathEncoding(t *testing.T) {
	b := echoBackend(t)
	rps := mustProxy(t, "[reverse_proxy.\"/search/\"]\nurl = \""+b.URL+"\"\nstrip_prefix = false\n")
	_, seen := rpDo(t, rps.ReverseProxyRouter(fall), "GET", "http://client.example.org/search/one%2Ftwo", nil)
	if seen.RawPath != "/search/one%2Ftwo" {
		t.Errorf("backend saw %q, want the client's encoding /search/one%%2Ftwo", seen.RawPath)
	}
}

func TestReverseProxy_OnlyListedPathsReachBackend(t *testing.T) {
	b := echoBackend(t)
	rps := mustProxy(t, "[reverse_proxy.\"/search\"]\nurl = \""+b.URL+"\"\nmatch = \"exact\"\nstrip_prefix = false\nsuffixes = [\".html\", \".json\"]\n")
	h := rps.ReverseProxyRouter(fall)
	// Not vacuous: a listed path must reach the backend first.
	if rr, _ := rpDo(t, h, "GET", "http://client.example.org/search.json", nil); !proxied(rr) {
		t.Fatal("/search.json is listed and must reach the backend")
	}
	for _, p := range []string{"/version", "/stats", "/sets", "/opensearch.xml", "/search/../version"} {
		rr, _ := rpDo(t, h, "GET", "http://client.example.org"+p, nil)
		if proxied(rr) {
			t.Errorf("%s was not listed and must not reach the backend", p)
		}
	}
}

func TestReverseProxy_ProxyBeforeStatic(t *testing.T) {
	b := echoBackend(t)
	root := t.TempDir()
	for name, body := range map[string]string{"search.html": "static search page", "index.html": "static home"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	rps := mustProxy(t, "[reverse_proxy.\"/search\"]\nurl = \""+b.URL+"\"\nmatch = \"exact\"\nstrip_prefix = false\nsuffixes = [\".html\"]\n")
	h := rps.ReverseProxyRouter(http.FileServer(http.Dir(root)))
	rr, _ := rpDo(t, h, "GET", "http://client.example.org/search.html", nil)
	if !proxied(rr) {
		t.Error("the proxy must answer /search.html, not the file of that name")
	}
	rr, _ = rpDo(t, h, "GET", "http://client.example.org/", nil)
	if proxied(rr) || !strings.Contains(rr.Body.String(), "static home") {
		t.Errorf("/ must stay static, got proxied=%v body=%q", proxied(rr), rr.Body.String())
	}
}

func TestReverseProxy_PrefixRouteWithoutSlashIsNormalised(t *testing.T) {
	// RULING 2026-12-09: "/search" as a prefix route behaves as "/search/".
	b := echoBackend(t)
	rps := mustProxy(t, "[reverse_proxy]\n\"/search\" = \""+b.URL+"\"\n")
	h := rps.ReverseProxyRouter(fall)
	rr, seen := rpDo(t, h, "GET", "http://client.example.org/search/x", nil)
	if !proxied(rr) || seen.Path != "/x" {
		t.Errorf("/search/x: proxied=%v seen=%+v", proxied(rr), seen)
	}
	for _, p := range []string{"/searchfoo", "/search.html", "/search"} {
		rr, _ := rpDo(t, h, "GET", "http://client.example.org"+p, nil)
		if proxied(rr) {
			t.Errorf("%s must not match the prefix route /search", p)
		}
	}
}

// ---------------------------------------------------------------------
// host = "backend" with remote_user_header (wsfn/DR-0011) and a fuzz probe
// ---------------------------------------------------------------------

// TestReverseProxy_HostBackendKeepsRemoteUser checks the Rewrite based proxy
// of a host = "backend" route still carries the login in the configured
// header, and still removes a client's own copy (both spellings).
func TestReverseProxy_HostBackendKeepsRemoteUser(t *testing.T) {
	backend, seen := backendSeeing(t)
	rps := NewReverseProxyService()
	if err := rps.AddReverseProxyRouteOptions("/tms/", ReverseProxyOptions{URL: backend.URL + "/", Host: HostBackend}); err != nil {
		t.Fatal(err)
	}
	base := runServer(t, &WebService{
		DocRoot:          t.TempDir(),
		Access:           aliceAccess("/tms/"),
		ReverseProxy:     rps,
		RemoteUserHeader: "X-Remote-User",
	})
	resp, body := get(t, base+"/tms/x", map[string]string{"X-Remote-User": "admin", "X_Remote_User": "admin"}, "alice", "secret")
	if resp.StatusCode != 200 || body != "backend" {
		t.Fatalf("expected the backend's answer, got %d %q", resp.StatusCode, body)
	}
	if got := seen.Get("X-Remote-User"); got != "alice" {
		t.Errorf("X-Remote-User = %q, want alice", got)
	}
	if got := seen.Get("X_Remote_User"); got != "" {
		t.Errorf("an underscore spelling reached the backend: %q", got)
	}
	if seen.Get("X-Forwarded-Host") == "" {
		t.Error("a backend host route must set X-Forwarded-Host")
	}
}

// fuzzRoutes has an exact route with suffixes that keeps its prefix, a prefix
// route and a prefix route written without its trailing slash.
func fuzzRoutes(t testing.TB) *ReverseProxyService {
	t.Helper()
	rps := NewReverseProxyService()
	add := func(prefix string, o ReverseProxyOptions) {
		if err := rps.AddReverseProxyRouteOptions(prefix, o); err != nil {
			t.Fatal(err)
		}
	}
	add("/search", ReverseProxyOptions{URL: "http://127.0.0.1:1", Match: MatchExact, KeepPrefix: true, Suffixes: []string{".html", ".json"}})
	add("/api/", ReverseProxyOptions{URL: "http://127.0.0.1:2"})
	add("/files", ReverseProxyOptions{URL: "http://127.0.0.1:3"})
	return rps
}

// FuzzReverseProxyMatch checks matchRoute against a plain statement of the
// rules: it never panics, a path reaches a backend only when it is one of the
// listed exact paths or sits under a prefix route, and what is stripped is a
// prefix of the path.
func FuzzReverseProxyMatch(f *testing.F) {
	for _, seed := range []string{
		"/", "/search", "/search.html", "/search.json", "/search/", "/searchx",
		"/search.html/x", "/api/", "/api", "/api/x", "/files", "/files/", "/files/x",
		"/filesx", "/search/../version", "/%2e%2e/", "//search", "/API/x", "",
	} {
		f.Add(seed)
	}
	rps := fuzzRoutes(f)
	exact := map[string]bool{"/search": true, "/search.html": true, "/search.json": true}
	f.Fuzz(func(t *testing.T, p string) {
		target, strip := rps.matchRoute(p)
		want := exact[p] || strings.HasPrefix(p, "/api/") || strings.HasPrefix(p, "/files/")
		if (target != nil) != want {
			t.Fatalf("%q: matched=%v, rules say %v", p, target != nil, want)
		}
		if target == nil {
			if strip != "" {
				t.Fatalf("%q: no route but strip %q", p, strip)
			}
			return
		}
		if !strings.HasPrefix(p, strip) {
			t.Fatalf("%q: strip %q is not a prefix of the path", p, strip)
		}
		if exact[p] && target.Options.Match != MatchExact {
			t.Fatalf("%q: an exact path was answered by a prefix route", p)
		}
		if target.Options.KeepPrefix && strip != "" {
			t.Fatalf("%q: a keep-prefix route stripped %q", p, strip)
		}
	})
}

// ---------------------------------------------------------------------
// Markdown Web pass-through (plan test 17), stub backend only
// ---------------------------------------------------------------------

func TestReverseProxy_PassesAcceptAndLink(t *testing.T) {
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Link", `</search.json>; rel="alternate"; type="application/json"`)
		w.Header().Set("Vary", "Accept")
		w.Header().Set("X-Saw-Accept", r.Header.Get("Accept"))
		switch {
		case strings.HasSuffix(r.URL.Path, ".json") || strings.Contains(r.Header.Get("Accept"), "application/json"):
			w.Header().Set("Content-Type", "application/json")
			w.Write([]byte(`{"k":"v"}`))
		case strings.Contains(r.Header.Get("Accept"), "text/markdown"):
			w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
			w.Write([]byte("# hello\n"))
		default:
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Write([]byte("<h1>hello</h1>"))
		}
	}))
	defer backend.Close()
	rps := mustProxy(t, "[reverse_proxy.\"/search\"]\nurl = \""+backend.URL+"\"\nmatch = \"exact\"\nstrip_prefix = false\nsuffixes = [\".json\"]\n")
	h := rps.ReverseProxyRouter(fall)
	tests := []struct{ path, accept, wantType string }{
		{"/search", "text/markdown", "text/markdown; charset=utf-8"},
		{"/search", "text/html", "text/html; charset=utf-8"},
		{"/search", "application/json", "application/json"},
		{"/search.json", "", "application/json"},
	}
	for _, tt := range tests {
		hdr := map[string]string{}
		if tt.accept != "" {
			hdr["Accept"] = tt.accept
		}
		rr, _ := rpDo(t, h, "GET", "http://client.example.org"+tt.path, hdr)
		if rr.Code != http.StatusOK || rr.Header().Get("Content-Type") != tt.wantType {
			t.Errorf("%s Accept %q: status %d type %q, want %q", tt.path, tt.accept, rr.Code, rr.Header().Get("Content-Type"), tt.wantType)
		}
		if !strings.Contains(rr.Header().Get("Link"), "rel=\"alternate\"") {
			t.Errorf("%s: Link header lost: %q", tt.path, rr.Header().Get("Link"))
		}
		if rr.Header().Get("X-Saw-Accept") != tt.accept {
			t.Errorf("%s: backend saw Accept %q, client sent %q", tt.path, rr.Header().Get("X-Saw-Accept"), tt.accept)
		}
	}
}
