package main

import (
	"bytes"
	"encoding/base64"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/crypto/argon2"

	"github.com/caltechlibrary/wsfn"
)

// runWebaccess runs webaccess in process with args (without the program name)
// and returns its exit code, standard output and standard error.
func runWebaccess(args ...string) (int, string, string) {
	var out, eout bytes.Buffer
	code := run(append([]string{"webaccess"}, args...), strings.NewReader(""), &out, &eout)
	return code, out.String(), eout.String()
}

// withPassword makes webaccess read password from the terminal for one test,
// or fail with err when err is not nil.
func withPassword(t *testing.T, password string, err error) {
	t.Helper()
	saved := readPassword
	readPassword = func() ([]byte, error) { return []byte(password), err }
	t.Cleanup(func() { readPassword = saved })
}

// accessFile writes an access file with user alice (password "secret") and the
// given routes into dir and returns its path. The file name is unique per call.
func accessFile(t *testing.T, dir, name, encryption string, routes ...string) string {
	t.Helper()
	a := new(wsfn.Access)
	a.AuthType = "basic"
	a.Encryption = encryption
	a.Routes = routes
	if !a.UpdateAccess("alice", "secret") && encryption != "rot13" {
		t.Fatal("could not set up user alice")
	}
	p := filepath.Join(dir, name)
	if err := a.DumpAccess(p); err != nil {
		t.Fatal(err)
	}
	return p
}

// TestWebaccessExitCodes checks every failure path of webaccess gives the
// DR-0014 code its manual documents, and that failures say why on stderr.
func TestWebaccessExitCodes(t *testing.T) {
	dir := t.TempDir()
	missing := filepath.Join(dir, "absent.toml")
	bad := filepath.Join(dir, "bad.toml")
	if err := os.WriteFile(bad, []byte("routes = [unclosed\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	ioErr := errors.New("inappropriate ioctl for device")

	// Each case may change the file it works on, so each gets its own.
	n := 0
	fresh := func(routes ...string) string {
		n++
		return accessFile(t, dir, "a"+strings.Repeat("x", n)+".toml", "argon2id", routes...)
	}

	tests := []struct {
		name     string
		args     func() []string
		password string
		pwErr    error
		code     int
	}{
		// the standard options and help
		{"-help", func() []string { return []string{"-help"} }, "", nil, 0},
		{"-help TOPIC", func() []string { return []string{"-help", "passwords"} }, "", nil, 0},
		{"-version", func() []string { return []string{"-version"} }, "", nil, 0},
		{"-license", func() []string { return []string{"-license"} }, "", nil, 0},
		{"help", func() []string { return []string{"help"} }, "", nil, 0},
		{"help, unknown topic", func() []string { return []string{"help", "nosuchtopic"} }, "", nil, 2},
		// usage
		{"no arguments", func() []string { return nil }, "", nil, 2},
		{"unknown action", func() []string { return []string{"frobnicate", "f.toml"} }, "", nil, 2},
		{"unknown flag", func() []string { return []string{"-nosuchflag"} }, "", nil, 2},
		{"too many parameters", func() []string { return []string{"list", "f.toml", "u", "extra"} }, "", nil, 2},
		{"-o cannot be created", func() []string { return []string{"-o", filepath.Join(dir, "no", "o.txt"), "list", fresh()} }, "", nil, 73},
		// init
		{"init, target exists", func() []string { return []string{"init", fresh()} }, "", nil, 73},
		{"init, directory missing", func() []string { return []string{"init", filepath.Join(dir, "no", "n.toml")} }, "", nil, 73},
		{"init", func() []string { return []string{"init", filepath.Join(dir, "new.toml")} }, "", nil, 0},
		// list
		{"list, file missing", func() []string { return []string{"list", missing} }, "", nil, 66},
		{"list, file wrong", func() []string { return []string{"list", bad} }, "", nil, 78},
		{"list", func() []string { return []string{"list", fresh()} }, "", nil, 0},
		// remove: no such user is a negative answer
		{"remove, file missing", func() []string { return []string{"remove", missing, "alice"} }, "", nil, 66},
		{"remove, no such user", func() []string { return []string{"remove", fresh(), "bob"} }, "", nil, 1},
		{"remove", func() []string { return []string{"remove", fresh(), "alice"} }, "", nil, 0},
		// update
		{"update, no user", func() []string { return []string{"update", fresh()} }, "pw", nil, 2},
		{"update, terminal read fails", func() []string { return []string{"update", fresh(), "bob"} }, "", ioErr, 74},
		{"update, file missing", func() []string { return []string{"update", missing, "bob"} }, "pw", nil, 66},
		{"update, file wrong", func() []string { return []string{"update", bad, "bob"} }, "pw", nil, 78},
		{"update, unsupported encryption", func() []string { return []string{"update", accessFile(t, dir, "rot.toml", "rot13"), "bob"} }, "pw", nil, 78},
		{"update", func() []string { return []string{"update", fresh(), "bob"} }, "pw", nil, 0},
		// test: a wrong password is a negative answer
		{"test, file missing", func() []string { return []string{"test", missing, "alice"} }, "secret", nil, 66},
		{"test, terminal read fails", func() []string { return []string{"test", fresh(), "alice"} }, "", ioErr, 74},
		{"test, wrong password", func() []string { return []string{"test", fresh(), "alice"} }, "wrong", nil, 1},
		{"test, no such user", func() []string { return []string{"test", fresh(), "bob"} }, "secret", nil, 1},
		{"test", func() []string { return []string{"test", fresh(), "alice"} }, "secret", nil, 0},
		// routes
		{"routes, nothing else", func() []string { return []string{"routes"} }, "", nil, 2},
		{"routes, no file", func() []string { return []string{"routes", "update"} }, "", nil, 2},
		{"routes, file missing", func() []string { return []string{"routes", "list", missing} }, "", nil, 66},
		{"routes, file wrong", func() []string { return []string{"routes", "list", bad} }, "", nil, 78},
		{"routes, unknown action", func() []string { return []string{"routes", "frobnicate", fresh()} }, "", nil, 2},
		{"routes list", func() []string { return []string{"routes", "list", fresh("/private/")} }, "", nil, 0},
		{"routes update", func() []string { return []string{"routes", "update", fresh(), "/private/"} }, "", nil, 0},
		{"routes update, collides", func() []string { return []string{"routes", "update", fresh("/private/"), "/private/docs/"} }, "", nil, 1},
		{"routes remove", func() []string { return []string{"routes", "remove", fresh("/private/"), "/private/"} }, "", nil, 0},
		{"routes remove, no such route", func() []string { return []string{"routes", "remove", fresh("/private/"), "/other/"} }, "", nil, 1},
	}
	for _, tt := range tests {
		withPassword(t, tt.password, tt.pwErr)
		code, _, eout := runWebaccess(tt.args()...)
		if code != tt.code {
			t.Errorf("%s: expected exit %d, got %d (stderr %q)", tt.name, tt.code, code, strings.TrimSpace(eout))
			continue
		}
		if tt.code != 0 && strings.TrimSpace(eout) == "" {
			t.Errorf("%s: expected a message on stderr for exit %d", tt.name, tt.code)
		}
	}
}

// TestWebaccessTestSaysWhenAHashIsOlder checks a login that works with a hash
// made with older settings still exits 0 and says OK, and tells the person on
// standard error to set the password again, which is how a stored password
// moves to the current settings.
func TestWebaccessTestSaysWhenAHashIsOlder(t *testing.T) {
	dir := t.TempDir()
	current := accessFile(t, dir, "current.toml", "argon2id")
	// A hash made with 19 MiB and 2 iterations: one of OWASP's configurations,
	// but not the one this version writes.
	salt := []byte("0123456789abcdef")
	key := argon2.IDKey([]byte("secret"), salt, 2, 19456, 1, 32)
	enc := base64.RawStdEncoding
	older := "$argon2id$v=19$m=19456,t=2,p=1$" + enc.EncodeToString(salt) + "$" + enc.EncodeToString(key)
	p := filepath.Join(dir, "older.toml")
	if err := os.WriteFile(p, []byte("auth_type = \"basic\"\nencryption = \"argon2id\"\n[access.alice]\nhash = \""+older+"\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	withPassword(t, "secret", nil)

	code, out, eout := runWebaccess("test", current, "alice")
	if code != 0 || !strings.Contains(out, "OK") || strings.Contains(eout, "older settings") {
		t.Errorf("a current hash: expected exit 0, OK and no note, got %d %q %q", code, out, eout)
	}
	code, out, eout = runWebaccess("test", p, "alice")
	if code != 0 || !strings.Contains(out, "OK") {
		t.Errorf("an older hash: expected exit 0 and OK, got %d %q %q", code, out, eout)
	}
	if !strings.Contains(eout, "older settings") || !strings.Contains(eout, "webaccess update") {
		t.Errorf("an older hash: expected a note on standard error to run webaccess update, got %q", eout)
	}
}

// TestWebaccessOutput checks what a successful run writes: list names each
// user on standard output, routes list names each route, test says OK.
func TestWebaccessOutput(t *testing.T) {
	dir := t.TempDir()
	p := accessFile(t, dir, "a.toml", "argon2id", "/private/")
	withPassword(t, "secret", nil)
	if code, out, _ := runWebaccess("list", p); code != 0 || strings.TrimSpace(out) != "alice" {
		t.Errorf("list: expected exit 0 and %q, got %d and %q", "alice", code, out)
	}
	if code, out, _ := runWebaccess("routes", "list", p); code != 0 || strings.TrimSpace(out) != "/private/" {
		t.Errorf("routes list: expected exit 0 and %q, got %d and %q", "/private/", code, out)
	}
	if code, out, _ := runWebaccess("test", p, "alice"); code != 0 || !strings.Contains(out, "OK") {
		t.Errorf("test: expected exit 0 and OK, got %d and %q", code, out)
	}
	// A failed removal must not change the file.
	before, _ := os.ReadFile(p)
	if code, _, _ := runWebaccess("remove", p, "bob"); code != 1 {
		t.Errorf("remove: expected exit 1, got %d", code)
	}
	after, _ := os.ReadFile(p)
	if !bytes.Equal(before, after) {
		t.Errorf("expected a failed remove to leave the file unchanged")
	}
}
