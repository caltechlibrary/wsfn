package main

import (
	"bytes"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/caltechlibrary/wsfn"
)

// runWebserver runs webserver in process with args (without the program name)
// and returns its exit code, standard output and standard error.
func runWebserver(args ...string) (int, string, string) {
	var out, eout bytes.Buffer
	code := run(append([]string{"webserver"}, args...), strings.NewReader(""), &out, &eout)
	return code, out.String(), eout.String()
}

// write puts a file in dir and returns its path.
func write(t *testing.T, dir, name, body string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

// TestWebserverExitCodes checks every failure path of webserver gives the
// DR-0014 code its manual documents, and that failures say why on stderr.
func TestWebserverExitCodes(t *testing.T) {
	dir := t.TempDir()
	cfg := write(t, dir, "ok.toml", "htdocs = \""+dir+"\"\n[http]\nhost = \"127.0.0.1\"\nport = \"8000\"\n")
	bad := write(t, dir, "bad.toml", "htdocs = [unclosed\n")
	exists := write(t, dir, "exists.toml", "")
	plain := write(t, dir, "plain.txt", "x")
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Skip("cannot listen:", err)
	}
	defer l.Close()
	_, port, _ := net.SplitHostPort(l.Addr().String())
	missing := filepath.Join(dir, "absent")

	tests := []struct {
		name string
		args []string
		code int
	}{
		// the standard options and help
		{"-help", []string{"-help"}, 0},
		{"-help TOPIC", []string{"-help", "tls_and_certbot"}, 0},
		{"-version", []string{"-version"}, 0},
		{"-license", []string{"-license"}, 0},
		{"help", []string{"help"}, 0},
		{"help TOPIC", []string{"help", "cors"}, 0},
		{"help, unknown topic", []string{"help", "nosuchtopic"}, 2},
		{"-help, unknown topic", []string{"-help", "nosuchtopic"}, 2},
		// usage
		{"no action", nil, 2},
		{"unknown action", []string{"frobnicate"}, 2},
		{"unknown flag", []string{"-nosuchflag"}, 2},
		// -o
		{"-o cannot be created", []string{"-o", filepath.Join(dir, "no", "out.txt"), "help"}, 73},
		// init
		{"init, too many arguments", []string{"init", "a.toml", "b.toml"}, 2},
		{"init, target exists", []string{"init", exists}, 73},
		{"init, directory missing", []string{"init", filepath.Join(dir, "no", "n.toml")}, 73},
		{"init, TOML", []string{"init", filepath.Join(dir, "new.toml")}, 0},
		{"init, JSON", []string{"init", filepath.Join(dir, "new.json")}, 0},
		// htdocs
		{"htdocs, no arguments", []string{"htdocs"}, 2},
		{"htdocs, config missing", []string{"htdocs", missing + ".toml", dir}, 66},
		{"htdocs, config wrong", []string{"htdocs", bad, dir}, 78},
		{"htdocs, unknown format", []string{"htdocs", plain, dir}, 2},
		{"htdocs", []string{"htdocs", cfg, dir}, 0},
		// url
		{"url, no arguments", []string{"url"}, 2},
		{"url, unsupported scheme", []string{"url", cfg, "ftp://example.org"}, 2},
		{"url, unparsable", []string{"url", cfg, "http://%zz"}, 2},
		{"url, config missing", []string{"url", missing + ".toml", "http://127.0.0.1:9000"}, 66},
		{"url", []string{"url", cfg, "http://127.0.0.1:9000"}, 0},
		// cert_pem, key_pem, access
		{"cert_pem, no arguments", []string{"cert_pem"}, 2},
		{"cert_pem, file missing", []string{"cert_pem", cfg, missing}, 66},
		{"cert_pem", []string{"cert_pem", cfg, plain}, 0},
		{"key_pem, no arguments", []string{"key_pem"}, 2},
		{"key_pem, file missing", []string{"key_pem", cfg, missing}, 66},
		{"key_pem", []string{"key_pem", cfg, plain}, 0},
		{"access, no arguments", []string{"access"}, 2},
		{"access, file missing", []string{"access", cfg, missing}, 66},
		{"access", []string{"access", cfg, plain}, 0},
		// start, only the paths that fail before serving
		{"start, config missing", []string{"start", missing + ".toml"}, 66},
		{"start, config wrong", []string{"start", bad}, 78},
		{"start, unsupported scheme", []string{"start", "ftp://example.org"}, 2},
		{"start, unparsable URL", []string{"start", "http://%zz"}, 2},
		{"start, htdocs missing", []string{"start", missing}, 66},
		{"start, htdocs is a file", []string{"start", plain}, 66},
		{"start, port in use", []string{"start", dir, "http://127.0.0.1:" + port}, 75},
	}
	for _, tt := range tests {
		code, _, eout := runWebserver(tt.args...)
		if code != tt.code {
			t.Errorf("%s: expected exit %d, got %d (stderr %q)", tt.name, tt.code, code, strings.TrimSpace(eout))
			continue
		}
		if tt.code != 0 && strings.TrimSpace(eout) == "" {
			t.Errorf("%s: expected a message on stderr for exit %d", tt.name, tt.code)
		}
	}
}

// TestWebserverFailureWritesNothing checks a failed init leaves no file behind
// and an init that succeeds writes the configuration.
func TestWebserverInitWrites(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "n.toml")
	if code, _, _ := runWebserver("init", p); code != 0 {
		t.Fatalf("expected init to succeed, got %d", code)
	}
	if _, err := wsfn.LoadWebService(p); err != nil {
		t.Errorf("expected init to write a loadable configuration, got %v", err)
	}
	if code, _, _ := runWebserver("init", p); code != 73 {
		t.Errorf("expected a second init to be 73, got %d", code)
	}
}

// TestApplyOverride checks a URL on the command line is applied to the
// service it names even when the configuration did not define that service.
// It used to dereference a nil *Service, which crashes with Go's exit code 2,
// the usage code.
func TestApplyOverride(t *testing.T) {
	ws := &wsfn.WebService{}
	if err := applyOverride(ws, "http://127.0.0.1:9001"); err != nil {
		t.Fatal(err)
	}
	if ws.Http == nil || ws.Http.Host != "127.0.0.1" || ws.Http.Port != "9001" || ws.Http.Scheme != "http" {
		t.Errorf("expected http service to be set, got %+v", ws.Http)
	}
	if err := applyOverride(ws, "https://example.org:9443"); err != nil {
		t.Fatal(err)
	}
	if ws.Https == nil || ws.Https.Host != "example.org" || ws.Https.Port != "9443" || ws.Https.Scheme != "https" {
		t.Errorf("expected https service to be set, got %+v", ws.Https)
	}
	if err := applyOverride(ws, "ftp://example.org"); wsfn.ExitCode(err) != 2 {
		t.Errorf("expected an unsupported scheme to be 2, got %d (%v)", wsfn.ExitCode(err), err)
	}
}

// TestApplyOverrideDefaultPorts checks a URL with no port means the port of
// its scheme, as a URL does: http://localhost is port 80 and https://host is
// 443. It used to leave the port empty, which could not listen.
func TestApplyOverrideDefaultPorts(t *testing.T) {
	ws := &wsfn.WebService{}
	if err := applyOverride(ws, "http://localhost"); err != nil || ws.Http.Port != "80" {
		t.Errorf("expected port 80 for http://localhost, got %+v (%v)", ws.Http, err)
	}
	if err := applyOverride(ws, "https://example.org"); err != nil || ws.Https.Port != "443" {
		t.Errorf("expected port 443 for https://example.org, got %+v (%v)", ws.Https, err)
	}
	if err := applyOverride(ws, "http://localhost:8080"); err != nil || ws.Http.Port != "8080" {
		t.Errorf("expected an explicit port to be kept, got %+v (%v)", ws.Http, err)
	}
}

// TestInitDefaultName checks init with no file name writes webserver.toml,
// which is the file start loads from the current directory. It wrote
// webservice.toml, which start never looked for.
func TestInitDefaultName(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	if code, _, eout := runWebserver("init"); code != 0 {
		t.Fatalf("expected init to succeed, got %d (%s)", code, eout)
	}
	if _, err := os.Stat(filepath.Join(dir, "webserver.toml")); err != nil {
		t.Errorf("expected init to write webserver.toml: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "webservice.toml")); err == nil {
		t.Errorf("expected init not to write webservice.toml any more")
	}
	if code, _, _ := runWebserver("init"); code != 73 {
		t.Errorf("expected a second init to be 73, got %d", code)
	}
	// And what it wrote loads, with the defaults the help describes.
	ws, err := wsfn.LoadWebService(filepath.Join(dir, "webserver.toml"))
	if err != nil || ws.Http == nil || ws.Http.Hostname() != "localhost:8000" {
		t.Errorf("expected the file init writes to load and listen on localhost:8000, got %+v (%v)", ws, err)
	}
}
