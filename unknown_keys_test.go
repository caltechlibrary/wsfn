package wsfn

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/BurntSushi/toml"
)

// Tests for wsfn/DR-0014: a key that a configuration file or an access file
// names and the program does not read is a configuration error (exit 78) that
// names the key. It used to be ignored without a word, so route_user for
// route_users left a path open that the author meant to protect.

func writeConfig(t *testing.T, name, src string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(p, []byte(src), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

// TestUnknownKeysAreRefusedWhenAConfigurationLoads checks each place a key can
// be misspelled, in both formats, for a configuration file and an access file.
func TestUnknownKeysAreRefusedWhenAConfigurationLoads(t *testing.T) {
	tests := []struct {
		name, file, src, key string
		load                 func(string) error
	}{
		{"toml top level", "w.toml", "htdocs = \".\"\nbogus = 1\n", "bogus", loadWS},
		{"toml access", "w.toml", "htdocs = \".\"\n[access]\nauth_type = \"basic\"\nroute_user = { \"/a/\" = [\"x\"] }\n", "access.route_user", loadWS},
		{"toml cors", "w.toml", "htdocs = \".\"\n[cors]\norigins = [\"https://a.example.org\"]\nzz = 1\n", "cors.zz", loadWS},
		{"toml cors_routes", "w.toml", "htdocs = \".\"\n[cors_routes.\"/api/\"]\noff = true\nogrins = [\"x\"]\n", "ogrins", loadWS},
		{"toml http", "w.toml", "htdocs = \".\"\n[http]\nhost = \"localhost\"\nport = \"8000\"\nprot = \"x\"\n", "http.prot", loadWS},
		{"json top level", "w.json", `{"htdocs": ".", "bogus": 1}`, "bogus", loadWS},
		{"json access", "w.json", `{"htdocs": ".", "access": {"auth_type": "basic", "route_user": {"/a/": ["x"]}}}`, "route_user", loadWS},
		{"json cors", "w.json", `{"htdocs": ".", "cors": {"origins": ["https://a.example.org"], "zz": 1}}`, "zz", loadWS},
		{"toml access file", "access.toml", "auth_type = \"basic\"\nroute_user = { \"/a/\" = [\"x\"] }\n", "route_user", loadAF},
		{"json access file", "access.json", `{"auth_type": "basic", "route_user": {"/a/": ["x"]}}`, "route_user", loadAF},
	}
	for _, tt := range tests {
		err := tt.load(writeConfig(t, tt.file, tt.src))
		if err == nil || ExitCode(err) != 78 {
			t.Errorf("%s: expected a configuration error (78), got %v", tt.name, err)
			continue
		}
		if !strings.Contains(err.Error(), tt.key) {
			t.Errorf("%s: the error does not name %q: %v", tt.name, tt.key, err)
		}
	}
}

func loadWS(p string) error {
	_, err := LoadWebService(p)
	return err
}

func loadAF(p string) error {
	_, err := LoadAccess(p)
	return err
}

// TestUnknownKeysInAnAccessFileNamedByAConfigurationAreRefused checks the path
// a real site takes: the access file is read through access_file.
func TestUnknownKeysInAnAccessFileNamedByAConfigurationAreRefused(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "access.toml"), []byte("auth_type = \"basic\"\nroute_user = { \"/a/\" = [\"x\"] }\n"), 0o600)
	p := filepath.Join(dir, "w.toml")
	os.WriteFile(p, []byte("htdocs = \".\"\naccess_file = \""+filepath.Join(dir, "access.toml")+"\"\n"), 0o600)
	if err := loadWS(p); err == nil || ExitCode(err) != 78 || !strings.Contains(err.Error(), "route_user") {
		t.Errorf("expected exit 78 naming route_user, got %v", err)
	}
}

// TestJSONFilesStillRefuseTextAfterTheValue checks the strict JSON decoder
// keeps what json.Unmarshal did: a file with anything after the value is not
// read, so a second object pasted after the first (and so ignored) is an error.
func TestJSONFilesStillRefuseTextAfterTheValue(t *testing.T) {
	for _, src := range []string{
		`{"htdocs": "."} {"htdocs": "/other"}`,
		`{"htdocs": "."} garbage`,
	} {
		for name, load := range map[string]func(string) error{"configuration": loadWS, "access file": loadAF} {
			file, text := "w.json", src
			if name == "access file" {
				file, text = "access.json", strings.ReplaceAll(src, `"htdocs"`, `"auth_type"`)
			}
			if err := load(writeConfig(t, file, text)); err == nil || ExitCode(err) != 78 {
				t.Errorf("%s %q: expected a configuration error (78), got %v", name, text, err)
			}
		}
	}
}

// TestOldFormatAccessFilesKeepTheirOwnMessage checks that the salt and key of
// the old access file format are not reported as unknown keys: Validate says
// which user, and to set each password again, in both formats and also when
// the access section is inside a configuration file.
func TestOldFormatAccessFilesKeepTheirOwnMessage(t *testing.T) {
	tests := []struct {
		name, file, src string
		load            func(string) error
	}{
		{"toml access file", "old.toml", "auth_type = \"basic\"\n[access.alice]\nsalt = [1, 2, 3]\nkey = [4, 5, 6]\n", loadAF},
		{"json access file", "old.json", `{"auth_type": "basic", "access": {"alice": {"salt": [1, 2, 3], "key": [4, 5, 6]}}}`, loadAF},
		{"toml in a configuration", "w.toml", "htdocs = \".\"\n[access]\nauth_type = \"basic\"\n[access.access.alice]\nsalt = [1, 2, 3]\nkey = [4, 5, 6]\n", loadWS},
	}
	for _, tt := range tests {
		err := tt.load(writeConfig(t, tt.file, tt.src))
		if err == nil || ExitCode(err) != 78 || !strings.Contains(err.Error(), "alice") || !strings.Contains(err.Error(), "webaccess update") {
			t.Errorf("%s: expected exit 78 naming alice and saying to use webaccess update, got %v", tt.name, err)
		}
	}
}

// TestUnknownKeysAreAllNamed checks that a file with several mistakes lists
// them all, so the author fixes them in one pass (TOML only: the JSON decoder
// stops at the first).
func TestUnknownKeysAreAllNamed(t *testing.T) {
	err := loadWS(writeConfig(t, "w.toml", "htdocs = \".\"\nbogus = 1\n[cors]\norigins = [\"*\"]\nzz = 1\n"))
	if err == nil || !strings.Contains(err.Error(), "bogus") || !strings.Contains(err.Error(), "cors.zz") {
		t.Errorf("expected both bogus and cors.zz named, got %v", err)
	}
}

// TestKnownKeysStillLoad checks the check refuses nothing it should accept: a
// file with every setting, including the reverse_proxy routes (whose keys are
// paths, not field names) and the tables keyed by a path.
func TestKnownKeysStillLoad(t *testing.T) {
	u := &Access{AuthType: "basic", Encryption: "argon2id"}
	u.UpdateAccess("alice", "secret")
	hash := u.Map["alice"].Hash
	src := fmt.Sprintf(`htdocs = "."
remote_user_header = "X-Remote-User"
no_static = true

[http]
host = "localhost"
port = "8000"

[cors]
origins = ["https://a.example.org"]

[cors_routes."/api/"]
off = true

[content_types]
".foo" = "text/x-foo"

[redirects]
"/old/" = "/new/"

[reverse_proxy]
"/api/" = "http://127.0.0.1:9000"

[response_headers."/tms/"]
Cache-Control = "no-cache"

[access]
auth_type = "basic"
routes = ["/tms/"]

[access.route_users]
"/tms/" = ["alice"]

[access.access.alice]
hash = "%s"
`, hash)
	if err := loadWS(writeConfig(t, "w.toml", src)); err != nil {
		t.Errorf("a file of known keys must load: %v", err)
	}
	js := `{"htdocs": ".", "no_static": true, "http": {"host": "localhost", "port": "8000"},
"reverse_proxy": {"/api/": "http://127.0.0.1:9000"},
"response_headers": {"/tms/": {"Cache-Control": "no-cache"}},
"access": {"auth_type": "basic", "routes": ["/tms/"], "route_users": {"/tms/": ["alice"]}, "access": {"alice": {"hash": "` + hash + `"}}}}`
	if err := loadWS(writeConfig(t, "w.json", js)); err != nil {
		t.Errorf("a JSON file of known keys must load: %v", err)
	}
}

// TestDumpedFilesLoadWithoutUnknownKeys checks what DumpWebService writes
// (webserver init, webaccess) is read back by the strict loader, with users in
// the access section: a key the dump writes and the loader does not read would
// now stop a server that the program itself configured.
func TestDumpedFilesLoadWithoutUnknownKeys(t *testing.T) {
	for _, ext := range []string{"toml", "json"} {
		a := &Access{AuthType: "basic", Encryption: "argon2id", AuthName: "test", Routes: []string{"/tms/"},
			RouteUsers: map[string][]string{"/tms/": {"alice"}}}
		a.UpdateAccess("alice", "secret")
		ws := &WebService{
			DocRoot: ".",
			Http:    &Service{Scheme: "http", Host: "localhost", Port: "8000"},
			Access:  a,
			ReverseProxy: func() *ReverseProxyService {
				r := &ReverseProxyService{}
				if err := r.AddReverseProxyRoute("/api/", "http://127.0.0.1:9000"); err != nil {
					t.Fatal(err)
				}
				return r
			}(),
			ResponseHeaders: map[string]map[string]string{"/tms/": {"Cache-Control": "no-cache"}},
		}
		p := filepath.Join(t.TempDir(), "web."+ext)
		if err := ws.DumpWebService(p); err != nil {
			t.Fatalf("%s: %v", ext, err)
		}
		if _, err := LoadWebService(p); err != nil {
			t.Errorf("%s: the dumped file does not load: %v", ext, err)
		}
		ap := filepath.Join(t.TempDir(), "access."+ext)
		if err := a.DumpAccess(ap); err != nil {
			t.Fatalf("%s: %v", ext, err)
		}
		if _, err := LoadAccess(ap); err != nil {
			t.Errorf("%s: the dumped access file does not load: %v", ext, err)
		}
	}
}

// TestDocumentedTOMLExamplesUseKnownKeys checks every ```toml block in docs/
// and the README: each must decode with no undecoded key as a configuration
// file or as an access file, so the documentation does not teach a setting the
// loader now refuses.
func TestDocumentedTOMLExamplesUseKnownKeys(t *testing.T) {
	block := regexp.MustCompile("(?s)```toml\n(.*?)```")
	files, _ := filepath.Glob("docs/*.md")
	files = append(files, "README.md")
	for _, f := range files {
		src, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		for i, m := range block.FindAllStringSubmatch(string(src), -1) {
			var ws WebService
			md, err := toml.Decode(m[1], &ws)
			if err != nil {
				continue // not a whole file (a fragment or a template with placeholders)
			}
			if len(md.Undecoded()) == 0 {
				continue
			}
			var a Access
			md2, err := toml.Decode(m[1], &a)
			if err == nil && len(md2.Undecoded()) == 0 {
				continue
			}
			t.Errorf("%s, toml block %d: keys the program does not read: %v", f, i+1, md.Undecoded())
		}
	}
}
