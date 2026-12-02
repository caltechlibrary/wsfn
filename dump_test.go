package wsfn

import (
	"path/filepath"
	"testing"
)

// TestDumpKeepsTheDR0011Settings checks a configuration written with
// DumpWebService and loaded again still has remote_user_header,
// response_headers, cors_routes and no_static (wsfn/DR-0011): the dump copies
// field by field, and a field it does not name is dropped without a word.
func TestDumpKeepsTheDR0011Settings(t *testing.T) {
	for _, ext := range []string{"toml", "json"} {
		ws := &WebService{
			DocRoot:          ".",
			Http:             &Service{Scheme: "http", Host: "localhost", Port: "8000"},
			RemoteUserHeader: "X-Remote-User",
			NoStatic:         true,
			ResponseHeaders:  map[string]map[string]string{"/tms/": {"Cache-Control": "no-cache"}},
			CORSRoutes: map[string]*CORSPolicy{
				"/api/": {Off: true},
				"/app/": {Origins: []string{"https://app.example.org"}},
			},
		}
		p := filepath.Join(t.TempDir(), "web."+ext)
		if err := ws.DumpWebService(p); err != nil {
			t.Fatalf("%s: %v", ext, err)
		}
		got, err := LoadWebService(p)
		if err != nil {
			t.Fatalf("%s: the dumped file does not load: %v", ext, err)
		}
		if got.RemoteUserHeader != "X-Remote-User" {
			t.Errorf("%s: remote_user_header was dropped: %q", ext, got.RemoteUserHeader)
		}
		if !got.NoStatic {
			t.Errorf("%s: no_static was dropped", ext)
		}
		if got.ResponseHeaders["/tms/"]["Cache-Control"] != "no-cache" {
			t.Errorf("%s: response_headers was dropped: %+v", ext, got.ResponseHeaders)
		}
		if got.CORSRoutes["/api/"] == nil || !got.CORSRoutes["/api/"].Off || got.CORSRoutes["/app/"] == nil || got.CORSRoutes["/app/"].Origins[0] != "https://app.example.org" {
			t.Errorf("%s: cors_routes was dropped: %+v", ext, got.CORSRoutes)
		}
	}
}
