package wsfn

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestContentTypesAreValidated checks a content type that cannot be sent is
// refused when the configuration loads (exit 78): the type goes in a header, so
// it is ASCII and a type/subtype, and the extension is a real extension.
func TestContentTypesAreValidated(t *testing.T) {
	good := []map[string]string{
		{".xml": "application/xml"},
		{"xml": "application/xml"},
		{".wasm": "application/wasm", ".tar.gz": "application/gzip"},
		{".md": "text/plain; charset=utf-8"},
		{".svg": "image/svg+xml"},
	}
	for _, m := range good {
		if err := validateContentTypes(m); err != nil {
			t.Errorf("%v: expected it to be valid, got %v", m, err)
		}
	}
	bad := []struct {
		name string
		m    map[string]string
	}{
		{"no slash", map[string]string{".x": "notatype"}},
		{"empty type", map[string]string{".x": ""}},
		{"empty subtype", map[string]string{".x": "text/"}},
		{"two slashes", map[string]string{".x": "text/a/b"}},
		{"non-ASCII", map[string]string{".x": "text/café"}},
		{"line break", map[string]string{".x": "text/plain\r\nX-Injected: 1"}},
		{"bad parameter", map[string]string{".x": "text/plain; charset"}},
		{"empty extension", map[string]string{"": "text/plain"}},
		{"only a dot", map[string]string{".": "text/plain"}},
		{"extension with a slash", map[string]string{"a/b": "text/plain"}},
		{"extension with a space", map[string]string{".a b": "text/plain"}},
		{"two keys for one extension", map[string]string{".xml": "a/b", "XML": "c/d"}},
	}
	for _, tt := range bad {
		err := validateContentTypes(tt.m)
		if err == nil || ExitCode(err) != 78 {
			t.Errorf("%s: expected a configuration error (78), got %v", tt.name, err)
		}
	}
}

// TestContentTypeRouter checks what the router sets: the configured type for
// the extension of the path, matched without regard to case, the longest
// matching extension winning, and nothing for a path it does not know.
func TestContentTypeRouter(t *testing.T) {
	h := ContentTypeRouter(map[string]string{
		".xyz": "application/x-probe", "XML": "application/x-probe-xml",
		".gz": "application/gzip", ".tar.gz": "application/x-tar-gz",
	}, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	tests := map[string]string{
		"/a.xyz":         "application/x-probe",
		"/A.XYZ":         "application/x-probe",
		"/dir/a.xml":     "application/x-probe-xml",
		"/a.xyz?x=1":     "application/x-probe",
		"/b.tar.gz":      "application/x-tar-gz",
		"/b.gz":          "application/gzip",
		"/none":          "",
		"/a.unknown":     "",
		"/xyz":           "",
		"/dir.xyz/plain": "",
	}
	for target, want := range tests {
		rec := do(h, "GET", target, nil)
		if got := rec.Header().Get("Content-Type"); got != want {
			t.Errorf("%s: expected %q, got %q", target, want, got)
		}
	}
}

// TestContentTypesLoadWithConfiguration checks a configuration with a bad
// content type does not load, naming the file.
func TestContentTypesLoadWithConfiguration(t *testing.T) {
	dir := t.TempDir()
	ok := writeTemp(t, dir, "ok.toml", "htdocs = \""+dir+"\"\n[content_types]\n\".xml\" = \"application/xml\"\n")
	bad := writeTemp(t, dir, "bad.toml", "htdocs = \""+dir+"\"\n[content_types]\n\".xml\" = \"notatype\"\n")
	if _, err := LoadWebService(ok); err != nil {
		t.Errorf("expected a valid content type to load, got %v", err)
	}
	if _, err := LoadWebService(bad); err == nil || ExitCode(err) != 78 || !strings.Contains(err.Error(), "bad.toml") {
		t.Errorf("expected a configuration error naming the file, got %v", err)
	}
}

// TestRunAppliesContentTypes checks the running server sends the configured
// types. It once loaded them and did nothing: .xml configured as
// application/x-probe-xml was still sent as application/xml.
func TestRunAppliesContentTypes(t *testing.T) {
	root := t.TempDir()
	for name, body := range map[string]string{"note.xyz": "x", "file.xml": "<a/>", "notes.md": "# n", "index.html": "<h1>h</h1>"} {
		os.WriteFile(filepath.Join(root, name), []byte(body), 0o644)
	}
	base := runServer(t, &WebService{DocRoot: root, ContentTypes: map[string]string{
		".xyz": "application/x-probe", ".xml": "application/x-probe-xml", "md": "text/x-markdown",
	}})
	for target, want := range map[string]string{
		"/note.xyz":  "application/x-probe",
		"/file.xml":  "application/x-probe-xml",
		"/notes.md":  "text/x-markdown",
		"/":          "text/html; charset=utf-8",
		"/index.html": "text/html; charset=utf-8",
	} {
		resp, err := http.Get(base + target)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if got := resp.Header.Get("Content-Type"); got != want {
			t.Errorf("%s: expected %q, got %q", target, want, got)
		}
	}
}

// TestRunRefusesBadContentTypes checks Run will not start with a content type
// that cannot be sent.
func TestRunRefusesBadContentTypes(t *testing.T) {
	ws := &WebService{DocRoot: t.TempDir(), Http: &Service{Scheme: "http", Host: "127.0.0.1", Port: "0"}, ContentTypes: map[string]string{".x": "notatype"}}
	if got := runOrTimeout(t, ws); got != 78 {
		t.Errorf("expected 78, got %d", got)
	}
}

// TestGzippedAssets checks a gzipped JSON or JavaScript file is sent with
// Content-Encoding: gzip and the type of the file inside, not as a gzip file:
// the browser undoes the encoding and must be told what it then has. Any other
// .gz file is a download and is left alone.
func TestGzippedAssets(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"data.json.gz", "script.js.gz", "archive.tar.gz", "plain.gz"} {
		os.WriteFile(filepath.Join(root, name), []byte("x"), 0o644)
	}
	fs, err := MakeSafeFileSystem(root)
	if err != nil {
		t.Fatal(err)
	}
	site := StaticRouter(MarkdownWebRouter(fs, StaticMethodRouter(http.FileServer(fs))))
	tests := []struct{ target, ctype, encoding string }{
		{"/data.json.gz", "application/json", "gzip"},
		{"/script.js.gz", "text/javascript", "gzip"},
		{"/archive.tar.gz", "application/gzip", ""},
		{"/plain.gz", "application/gzip", ""},
	}
	for _, tt := range tests {
		rec := do(site, "GET", tt.target, nil)
		if got := rec.Header().Get("Content-Type"); got != tt.ctype {
			t.Errorf("%s: expected Content-Type %q, got %q", tt.target, tt.ctype, got)
		}
		if got := rec.Header().Get("Content-Encoding"); got != tt.encoding {
			t.Errorf("%s: expected Content-Encoding %q, got %q", tt.target, tt.encoding, got)
		}
	}
}

// TestModuleScriptsAreJavaScript checks .mjs and .js are sent as
// text/javascript, which a browser requires to run an ES module
// (https://developer.mozilla.org/en-US/docs/Web/JavaScript/Guide/Modules).
// A configured [content_types] entry still wins.
func TestModuleScriptsAreJavaScript(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"m.mjs", "s.js", "UP.MJS", "o.mjs"} {
		os.WriteFile(filepath.Join(root, name), []byte("export const a = 1;"), 0o644)
	}
	base := runServer(t, &WebService{DocRoot: root, ContentTypes: map[string]string{".mjs": "application/javascript"}})
	plain := runServer(t, &WebService{DocRoot: root})
	for target, want := range map[string]string{"/m.mjs": "text/javascript", "/s.js": "text/javascript"} {
		if resp, _ := get(t, plain+target, nil, "", ""); resp.Header.Get("Content-Type") != want {
			t.Errorf("%s: expected %q, got %q", target, want, resp.Header.Get("Content-Type"))
		}
	}
	if resp, _ := get(t, base+"/o.mjs", nil, "", ""); resp.Header.Get("Content-Type") != "application/javascript" {
		t.Errorf("a configured type should win, got %q", resp.Header.Get("Content-Type"))
	}
}
