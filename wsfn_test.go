//
// wsfn_test.go test routines for wsfn.go
//
// @author R. S. Doiel, <rsdoiel@caltech.edu>
//
// Copyright (c) 2017, Caltech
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
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestIsDotPath(t *testing.T) {
	boolTests := map[string]bool{
		"":                        false,
		".":                       false,
		"./":                      false,
		"..":                      false,
		"recent/articles":         false,
		"./something else":        false,
		"./something/.git/config": true,
		"../../../":               false,
		".git":                    true,
		".ssh":                    true,
		"../../reoirwepoiewr/../poierwer/../.git/ewrpoiewrrwe/../../": false,
		"../../reoirwepoiewr/../poierwer/../.git/ewrpoiewrrwe/..":     true,
	}

	for p, expected := range boolTests {
		r := IsDotPath(p)
		if r != expected {
			t.Errorf("expected %t, got %t for %s", expected, r, p)
		}
	}
}

func TestAcceptsMarkdown(t *testing.T) {
	tests := map[string]bool{
		"":                                        false,
		"text/html,application/xhtml+xml,*/*":     false,
		"*/*":                                     false,
		"text/markdown, text/x-opml":              true,
		"text/x-opml,TEXT/Markdown":               true,
		"text/markdown;q=0.9, text/html":          true,
		"text/markdown;q=0, text/html":            false,
		"text/markdown-extra":                     false,
	}
	for accept, expected := range tests {
		if got := AcceptsMarkdown(accept); got != expected {
			t.Errorf("AcceptsMarkdown(%q) expected %t, got %t", accept, expected, got)
		}
	}
}

func TestIsWellKnownFile(t *testing.T) {
	tests := map[string]bool{
		"/.well-known/toc.opml":    true,
		"/.well-known/bonbon.json": true,
		"/.well-known/secret.txt":  false,
		"/.well-known/":            false,
		"/.well-known/../.git/x":   false,
		"/.git/config":             false,
		// a folder may have its own files (BonBon skill document, "Writing a site")
		"/a/.well-known/toc.opml":      true,
		"/a/b/.well-known/bonbon.json": true,
		"/a/.well-known/secret.txt":    false,
		"/a/.well-known/":              false,
		"/a/.well-known":               false,
		"/a/toc.opml":                  false,
		// the exemption never reaches a path with any other dot part
		"/a/.git/.well-known/toc.opml":        false,
		"/.git/a/.well-known/toc.opml":        false,
		"/.well-known/.well-known/toc.opml":   false,
		"/a/.well-known/.hidden/toc.opml":     false,
		"/a/.well-known/toc.opml/more":        false,
		"/a/.well-known/../.git/toc.opml":     false,
		"/a/../.well-known/toc.opml":          false,
		"//.well-known/toc.opml":              false,
		// the ACME HTTP-01 challenge (certbot --webroot): a token file at the top of the site
		"/.well-known/acme-challenge/LoqXcYV8q5ONbJQxbmR7SCTNo3tiAXDfowyjxAjEuX0": true,
		"/.well-known/acme-challenge/abc_DEF-123":                                  true,
		"/.well-known/acme-challenge/":                                             false,
		"/.well-known/acme-challenge":                                              false,
		"/.well-known/acme-challenge/.hidden":                                      false,
		"/.well-known/acme-challenge/a/b":                                          false,
		"/.well-known/acme-challenge/a.b":                                          false,
		"/.well-known/acme-challenge/with space":                                   false,
		"/.well-known/acme-challenge/%2e%2e":                                       false,
		"/.well-known/acme-challenge/../../.git/config":                            false,
		"/a/.well-known/acme-challenge/abc_DEF-123":                                false,
		"/.git/.well-known/acme-challenge/abc_DEF-123":                             false,
		"/.well-known/acme-challenge/" + strings.Repeat("a", 129):                  false,
		"a/.well-known/toc.opml":              false,
		"":                                    false,
	}
	for p, expected := range tests {
		if got := IsWellKnownFile(p); got != expected {
			t.Errorf("IsWellKnownFile(%q) expected %t, got %t", p, expected, got)
		}
	}
}

func TestMarkdownWeb(t *testing.T) {
	root := t.TempDir()
	files := map[string]string{
		"index.html":               "<h1>home html</h1>",
		"index.md":                 "# home md",
		"about.html":               "<h1>about html</h1>",
		"about.md":                 "# about md",
		"plain.html":               "<h1>plain html</h1>",
		"notes.md":                 "# notes",
		"long.markdown":            "# long",
		"docs/index.md":            "# docs md",
		".well-known/toc.opml":     "<opml/>",
		".well-known/bonbon.json":  "{}",
		".well-known/secret.txt":   "no",
		"docs/.well-known/toc.opml":     "<opml id=\"docs\"/>",
		"docs/.well-known/bonbon.json":  "{\"cname\": \"docs\"}",
		"docs/.well-known/secret.txt":   "no",
		"docs/.git/.well-known/toc.opml": "no",
		".git/config":              "no",
	}
	for name, body := range files {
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
	handler := StaticRouter(MarkdownWebRouter(fs, http.FileServer(fs)))
	const md = "text/markdown; charset=utf-8"
	const bonbon = "text/markdown, text/x-opml"

	tests := []struct {
		name, path, accept string
		status             int
		ctype, body, loc   string
		vary               bool
	}{
		{"md file", "/notes.md", "", 200, md, "# notes", "", false},
		{"markdown ext", "/long.markdown", "", 200, md, "# long", "", false},
		{"folder, browser", "/", "text/html,*/*", 200, "text/html; charset=utf-8", "<h1>home html</h1>", "", true},
		{"folder, bonbon", "/", bonbon, 200, md, "# home md", "/index.md", true},
		{"subfolder, bonbon", "/docs/", bonbon, 200, md, "# docs md", "/docs/index.md", true},
		{"html url, bonbon", "/about.html", bonbon, 200, md, "# about md", "/about.md", true},
		{"html url, browser", "/about.html", "", 200, "text/html; charset=utf-8", "<h1>about html</h1>", "", true},
		{"bare url, bonbon", "/about", bonbon, 200, md, "# about md", "/about.md", true},
		{"html only, bonbon", "/plain.html", bonbon, 200, "text/html; charset=utf-8", "<h1>plain html</h1>", "", false},
		{"toc", "/.well-known/toc.opml", "", 200, "text/x-opml; charset=utf-8", "<opml/>", "", false},
		{"bonbon.json", "/.well-known/bonbon.json", "", 200, "", "{}", "", false},
		{"other well-known", "/.well-known/secret.txt", "", 403, "", "", "", false},
		{"nested toc", "/docs/.well-known/toc.opml", "", 200, "text/x-opml; charset=utf-8", "<opml id=\"docs\"/>", "", false},
		{"nested bonbon.json", "/docs/.well-known/bonbon.json", "", 200, "", "{\"cname\": \"docs\"}", "", false},
		{"nested other well-known", "/docs/.well-known/secret.txt", "", 403, "", "", "", false},
		{"nested under a dot directory", "/docs/.git/.well-known/toc.opml", "", 403, "", "", "", false},
		{"nested well-known directory itself", "/docs/.well-known/", bonbon, 403, "", "", "", false},
		{"dot dir", "/.git/config", "", 403, "", "", "", false},
		{"dot dir via accept", "/.git/", bonbon, 403, "", "", "", false},
	}
	for _, tc := range tests {
		req := httptest.NewRequest("GET", tc.path, nil)
		if tc.accept != "" {
			req.Header.Set("Accept", tc.accept)
		}
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != tc.status {
			t.Errorf("%s: status expected %d, got %d", tc.name, tc.status, rec.Code)
			continue
		}
		if tc.status != 200 {
			continue
		}
		if tc.ctype != "" && rec.Header().Get("Content-Type") != tc.ctype {
			t.Errorf("%s: content type expected %q, got %q", tc.name, tc.ctype, rec.Header().Get("Content-Type"))
		}
		if rec.Body.String() != tc.body {
			t.Errorf("%s: body expected %q, got %q", tc.name, tc.body, rec.Body.String())
		}
		if got := rec.Header().Get("Content-Location"); got != tc.loc {
			t.Errorf("%s: Content-Location expected %q, got %q", tc.name, tc.loc, got)
		}
		if got := rec.Header().Get("Vary") == "Accept"; got != tc.vary {
			t.Errorf("%s: Vary: Accept expected %t, got %t", tc.name, tc.vary, got)
		}
	}
}
