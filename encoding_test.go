package wsfn

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// isASCII reports whether s has only printable ASCII: what an HTTP header
// value built from our own data may contain. A header is bytes, not UTF-8:
// a browser reads the bytes above 0x7f as ISO-8859-1, so a UTF-8 rune in a
// header arrives mangled.
func isASCII(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < 0x20 || s[i] > 0x7e {
			return false
		}
	}
	return true
}

// TestContentLocationIsEncoded checks Content-Location is a URI reference in
// ASCII, with non-ASCII characters and spaces percent-encoded, and that it
// names the file that was sent.
func TestContentLocationIsEncoded(t *testing.T) {
	root := t.TempDir()
	for name, body := range map[string]string{
		"café.html": "<h1>h</h1>", "café.md": "# café",
		"a b.html": "<h1>h</h1>", "a b.md": "# a b",
		"日本語/index.html": "<h1>h</h1>", "日本語/index.md": "# nihongo",
		"q.html": "<h1>h</h1>", "q.md": "# q",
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
	site := StaticRouter(MarkdownWebRouter(fs, StaticMethodRouter(http.FileServer(fs))))
	tests := []struct {
		target, location, body string
	}{
		{"/caf%C3%A9.html", "/caf%C3%A9.md", "# café"},
		{"/caf%C3%A9", "/caf%C3%A9.md", "# café"},
		{"/a%20b.html", "/a%20b.md", "# a b"},
		{"/%E6%97%A5%E6%9C%AC%E8%AA%9E/", "/%E6%97%A5%E6%9C%AC%E8%AA%9E/index.md", "# nihongo"},
		{"/q.html", "/q.md", "# q"},
	}
	for _, tt := range tests {
		rec := do(site, "GET", tt.target, map[string]string{"Accept": "text/markdown"})
		got := rec.Header().Get("Content-Location")
		if got != tt.location {
			t.Errorf("%s: expected Content-Location %q, got %q", tt.target, tt.location, got)
		}
		if !isASCII(got) {
			t.Errorf("%s: Content-Location %q is not ASCII", tt.target, got)
		}
		if rec.Code != 200 || rec.Body.String() != tt.body {
			t.Errorf("%s: expected the Markdown file %q, got %d %q", tt.target, tt.body, rec.Code, rec.Body.String())
		}
	}
}

// TestAuthenticateHeader checks the Basic challenge is always one valid ASCII
// header, whatever the realm in the configuration says.
func TestAuthenticateHeader(t *testing.T) {
	tests := []struct {
		realm, want string
	}{
		{"plain", `Basic realm="plain"`},
		{"Restricted Area", `Basic realm="Restricted Area"`},
		{`He said "hi"`, `Basic realm="He said \"hi\""`},
		{`back\slash`, `Basic realm="back\\slash"`},
		{"Área restringida", `Basic realm="?rea restringida"`},
		{"line\r\nX-Injected: 1", `Basic realm="line??X-Injected: 1"`},
		{"", `Basic realm=""`},
	}
	for _, tt := range tests {
		if got := basicChallenge(tt.realm); got != tt.want {
			t.Errorf("realm %q: expected %s, got %s", tt.realm, tt.want, got)
		}
		if !isASCII(basicChallenge(tt.realm)) {
			t.Errorf("realm %q: challenge is not ASCII", tt.realm)
		}
	}
	// And the handlers send it.
	a := &Access{AuthType: "basic", Encryption: "argon2id", AuthName: `Say "hi"`, Routes: []string{"/p/"}}
	for name, h := range map[string]http.Handler{"Handler": a.Handler(http.NotFoundHandler()), "AccessHandler": AccessHandler(http.NotFoundHandler(), a)} {
		rec := do(h, "GET", "/p/x", nil)
		if got := rec.Header().Get("WWW-Authenticate"); got != `Basic realm="Say \"hi\""` {
			t.Errorf("%s: expected an escaped realm, got %q", name, got)
		}
	}
}

// TestAccessValidate checks a realm that cannot be sent is refused when the
// access file is loaded (exit 78): HTTP headers are ASCII, so a label with
// non-ASCII characters would reach the browser mangled.
func TestAccessValidate(t *testing.T) {
	dir := t.TempDir()
	good := writeTemp(t, dir, "good.toml", "auth_type = \"basic\"\nauth_name = \"Restricted Area\"\n")
	accented := writeTemp(t, dir, "accented.toml", "auth_type = \"basic\"\nauth_name = \"Área restringida\"\n")
	control := writeTemp(t, dir, "control.toml", "auth_type = \"basic\"\nauth_name = \"two\\nlines\"\n")
	if _, err := LoadAccess(good); err != nil {
		t.Errorf("expected an ASCII realm to load, got %v", err)
	}
	for name, p := range map[string]string{"non-ASCII": accented, "control character": control} {
		_, err := LoadAccess(p)
		if err == nil || ExitCode(err) != 78 || !strings.Contains(err.Error(), "auth_name") {
			t.Errorf("%s realm: expected a config error naming auth_name, got %v", name, err)
		}
	}
	// A realm in a web service configuration is checked the same way.
	cfg := writeTemp(t, dir, "web.toml", "htdocs = \""+dir+"\"\n[access]\nauth_type = \"basic\"\nauth_name = \"Área\"\n")
	if _, err := LoadWebService(cfg); err == nil || ExitCode(err) != 78 {
		t.Errorf("expected a web service with a non-ASCII realm to be refused (78), got %v", err)
	}
	// Run refuses it too, for a service built in code.
	ws := &WebService{DocRoot: dir, Http: &Service{Scheme: "http", Host: "127.0.0.1", Port: "0"}, Access: &Access{AuthName: "Área"}}
	if got := ExitCode(ws.Run()); got != 78 {
		t.Errorf("expected Run to refuse a non-ASCII realm (78), got %d", got)
	}
}

// TestCORSOriginsAreASCII checks an origin entry with raw non-ASCII
// characters is refused: browsers send an internationalised host in its
// punycode form, so the raw form could never match, and an echoed value must
// stay ASCII.
func TestCORSOriginsAreASCII(t *testing.T) {
	err := (&CORSPolicy{Origins: []string{"https://café.example"}}).Validate()
	if err == nil || ExitCode(err) != 78 || !strings.Contains(err.Error(), "punycode") {
		t.Errorf("expected a config error that says to use punycode, got %v", err)
	}
	if err := (&CORSPolicy{Origins: []string{"https://xn--caf-dma.example"}}).Validate(); err != nil {
		t.Errorf("expected the punycode form to be valid, got %v", err)
	}
}

// TestProxyKeepsEncodedPath checks the backend receives the path as the
// client sent it: an encoded slash stays encoded, so /api/one%2Ftwo is one
// path segment and not two.
func TestProxyKeepsEncodedPath(t *testing.T) {
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, r.RequestURI) }))
	defer backend.Close()
	handler, _ := proxyTo(t, backend.URL)
	tests := map[string]string{
		"/api/plain":                "/plain",
		"/api/caf%C3%A9":            "/caf%C3%A9",
		"/api/a%20b":                "/a%20b",
		"/api/one%2Ftwo":            "/one%2Ftwo",
		"/api/one%2Ftwo/three":      "/one%2Ftwo/three",
		"/api/a%2Bb":                "/a%2Bb",
		"/api/q?x=a%20b&y=%C3%A9":   "/q?x=a%20b&y=%C3%A9",
		"/api/k%2Fwith%2Fslashes?z": "/k%2Fwith%2Fslashes?z",
	}
	for target, want := range tests {
		rec := do(handler, "GET", target, nil)
		if rec.Body.String() != want {
			t.Errorf("client sent %s: expected the backend to see %q, got %q", target, want, rec.Body.String())
		}
	}
}
