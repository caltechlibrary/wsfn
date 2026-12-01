package wsfn

import (
	"errors"
	"fmt"
	"io/fs"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"testing"
)

// TestExitClassNumbers pins the numbers of the workspace exit codes
// (DR-0014): scripts read the numbers, not the names.
func TestExitClassNumbers(t *testing.T) {
	tests := []struct {
		class ExitClass
		want  int
	}{
		{ExitOK, 0}, {ExitNegative, 1}, {ExitUsage, 2}, {ExitData, 65}, {ExitNoInput, 66},
		{ExitUnavailable, 69}, {ExitInternal, 70}, {ExitCantCreate, 73}, {ExitIO, 74},
		{ExitTempFail, 75}, {ExitNoPermission, 77}, {ExitConfig, 78},
	}
	for _, tt := range tests {
		if int(tt.class) != tt.want {
			t.Errorf("expected class %s to be %d, got %d", tt.class, tt.want, int(tt.class))
		}
	}
}

// TestExitClassNames checks each class has the name DR-0014 gives it.
func TestExitClassNames(t *testing.T) {
	tests := map[ExitClass]string{
		ExitOK: "ok", ExitNegative: "negative", ExitUsage: "usage", ExitData: "data",
		ExitNoInput: "no_input", ExitUnavailable: "unavailable", ExitInternal: "internal",
		ExitCantCreate: "cant_create", ExitIO: "io", ExitTempFail: "temp_fail",
		ExitNoPermission: "no_permission", ExitConfig: "config",
	}
	for class, want := range tests {
		if got := class.String(); got != want {
			t.Errorf("expected %d to be named %q, got %q", int(class), want, got)
		}
	}
	if got := ExitClass(3).String(); got != "exit 3" {
		t.Errorf("expected %q, got %q", "exit 3", got)
	}
}

// TestExitConstructors checks each constructor makes an error of its class
// that keeps the message and the cause.
func TestExitConstructors(t *testing.T) {
	cause := errors.New("the cause")
	tests := []struct {
		name string
		err  error
		code int
	}{
		{"NegativeError", NegativeError(cause), 1},
		{"UsageError", UsageError(cause), 2},
		{"DataError", DataError(cause), 65},
		{"NoInputError", NoInputError(cause), 66},
		{"UnavailableError", UnavailableError(cause), 69},
		{"InternalError", InternalError(cause), 70},
		{"CantCreateError", CantCreateError(cause), 73},
		{"IOError", IOError(cause), 74},
		{"TempFailError", TempFailError(cause), 75},
		{"NoPermissionError", NoPermissionError(cause), 77},
		{"ConfigError", ConfigError(cause), 78},
	}
	for _, tt := range tests {
		if got := ExitCode(tt.err); got != tt.code {
			t.Errorf("%s: expected exit code %d, got %d", tt.name, tt.code, got)
		}
		if tt.err.Error() != "the cause" {
			t.Errorf("%s: expected the message of the cause, got %q", tt.name, tt.err.Error())
		}
		if !errors.Is(tt.err, cause) {
			t.Errorf("%s: expected the error to wrap its cause", tt.name)
		}
	}
	if err := UsageError(nil); err == nil || err.Error() == "" {
		t.Errorf("expected a nil cause to give a message, got %v", err)
	}
}

// TestExitCodeOfStandardErrors checks errors nothing classified take the class
// the standard library's error says, and anything else is internal (70).
func TestExitCodeOfStandardErrors(t *testing.T) {
	tests := []struct {
		name string
		err  error
		code int
	}{
		{"nil", nil, 0},
		{"missing file", fmt.Errorf("x: %w", fs.ErrNotExist), 66},
		{"refused file", fmt.Errorf("x: %w", fs.ErrPermission), 77},
		{"existing file", fmt.Errorf("x: %w", fs.ErrExist), 73},
		{"path error", &fs.PathError{Op: "write", Path: "x", Err: errors.New("disk full")}, 74},
		{"net error", &net.OpError{Op: "dial", Err: errors.New("refused")}, 69},
		{"url error", &url.Error{Op: "Get", URL: "x", Err: errors.New("refused")}, 69},
		{"unclassified", errors.New("what"), 70},
		{"classified wins over cause", UsageError(fs.ErrNotExist), 2},
	}
	for _, tt := range tests {
		if got := ExitCode(tt.err); got != tt.code {
			t.Errorf("%s: expected %d, got %d", tt.name, tt.code, got)
		}
	}
}

// writeTemp writes a file into dir and returns its path.
func writeTemp(t *testing.T, dir, name, body string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

// TestLoadExitCodes checks the loaders classify at the source: a missing file
// is 66, a file that is present but wrong is 78, a name with no known format is
// a usage error (2).
func TestLoadExitCodes(t *testing.T) {
	dir := t.TempDir()
	badTOML := writeTemp(t, dir, "bad.toml", "htdocs = [unclosed\n")
	badJSON := writeTemp(t, dir, "bad.json", "{not json")
	okAccess := writeTemp(t, dir, "access.toml", "auth_type = \"basic\"\n")
	badAccessRef := writeTemp(t, dir, "ref.toml", "htdocs = \".\"\naccess_file = \""+filepath.Join(dir, "absent.toml")+"\"\n")
	writeTemp(t, dir, "plain.txt", "x")
	tests := []struct {
		name string
		err  error
		code int
	}{
		{"web service missing", func() error { _, err := LoadWebService(filepath.Join(dir, "absent.toml")); return err }(), 66},
		{"web service bad TOML", func() error { _, err := LoadWebService(badTOML); return err }(), 78},
		{"web service bad JSON", func() error { _, err := LoadWebService(badJSON); return err }(), 78},
		{"web service unknown format", func() error { _, err := LoadWebService(filepath.Join(dir, "plain.txt")); return err }(), 2},
		{"web service names a missing access file", func() error { _, err := LoadWebService(badAccessRef); return err }(), 66},
		{"access missing", func() error { _, err := LoadAccess(filepath.Join(dir, "absent.toml")); return err }(), 66},
		{"access bad TOML", func() error { _, err := LoadAccess(badTOML); return err }(), 78},
		{"access bad JSON", func() error { _, err := LoadAccess(badJSON); return err }(), 78},
		{"access unknown format", func() error { _, err := LoadAccess(filepath.Join(dir, "plain.txt")); return err }(), 2},
		{"access ok", func() error { _, err := LoadAccess(okAccess); return err }(), 0},
	}
	for _, tt := range tests {
		if got := ExitCode(tt.err); got != tt.code {
			t.Errorf("%s: expected %d, got %d (%v)", tt.name, tt.code, got, tt.err)
		}
	}
}

// TestDumpExitCodes checks writing a file that cannot be created is 73, and
// a name with no known format is a usage error (2).
func TestDumpExitCodes(t *testing.T) {
	dir := t.TempDir()
	a := new(Access)
	ws := DefaultWebService()
	tests := []struct {
		name string
		err  error
		code int
	}{
		{"access in a missing directory", a.DumpAccess(filepath.Join(dir, "no", "a.toml")), 73},
		{"access unknown format", a.DumpAccess(filepath.Join(dir, "a.txt")), 2},
		{"web service in a missing directory", ws.DumpWebService(filepath.Join(dir, "no", "w.toml")), 73},
		{"web service JSON in a missing directory", ws.DumpWebService(filepath.Join(dir, "no", "w.json")), 73},
		{"web service unknown format", ws.DumpWebService(filepath.Join(dir, "w.txt")), 2},
		{"access ok", a.DumpAccess(filepath.Join(dir, "a.toml")), 0},
		{"web service ok", ws.DumpWebService(filepath.Join(dir, "w.toml")), 0},
	}
	for _, tt := range tests {
		if got := ExitCode(tt.err); got != tt.code {
			t.Errorf("%s: expected %d, got %d (%v)", tt.name, tt.code, got, tt.err)
		}
	}
}

// TestDocRootExitCodes checks a document root that is missing or not a
// directory is a missing input (66).
func TestDocRootExitCodes(t *testing.T) {
	dir := t.TempDir()
	file := writeTemp(t, dir, "f.txt", "x")
	_, errMissing := MakeSafeFileSystem(filepath.Join(dir, "absent"))
	_, errFile := MakeSafeFileSystem(file)
	_, errEmpty := MakeSafeFileSystem("")
	ws := &WebService{DocRoot: file}
	_, errWS := ws.SafeFileSystem()
	tests := []struct {
		name string
		err  error
		code int
	}{
		{"missing", errMissing, 66},
		{"not a directory", errFile, 66},
		{"not set", errEmpty, 2},
		{"web service, not a directory", errWS, 66},
	}
	for _, tt := range tests {
		if got := ExitCode(tt.err); got != tt.code {
			t.Errorf("%s: expected %d, got %d (%v)", tt.name, tt.code, got, tt.err)
		}
	}
}

// TestRunPreflightExitCodes checks Run refuses, before listening, a TLS
// certificate pair that is missing (66) or not a certificate (78).
func TestRunPreflightExitCodes(t *testing.T) {
	dir := t.TempDir()
	junk := writeTemp(t, dir, "junk.pem", "not a certificate")
	tests := []struct {
		name string
		cert string
		key  string
		code int
	}{
		{"missing cert", filepath.Join(dir, "absent-cert.pem"), junk, 66},
		{"missing key", junk, filepath.Join(dir, "absent-key.pem"), 66},
		{"not a certificate", junk, junk, 78},
	}
	for _, tt := range tests {
		ws := &WebService{DocRoot: dir, Https: &Service{Scheme: "https", Host: "127.0.0.1", Port: "0", CertPEM: tt.cert, KeyPEM: tt.key}}
		if got := ExitCode(ws.Run()); got != tt.code {
			t.Errorf("%s: expected %d, got %d", tt.name, tt.code, got)
		}
	}
}

// TestRunListenExitCodes checks Run reports a port already in use as a failure
// retrying may fix (75).
func TestRunListenExitCodes(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Skip("cannot listen:", err)
	}
	defer l.Close()
	_, port, _ := net.SplitHostPort(l.Addr().String())
	ws := &WebService{DocRoot: t.TempDir(), Http: &Service{Scheme: "http", Host: "127.0.0.1", Port: port}}
	if got := ExitCode(ws.Run()); got != 75 {
		t.Errorf("expected 75 for a port in use, got %d", got)
	}
}
