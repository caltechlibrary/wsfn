package wsfn

import (
	"bytes"
	"crypto/pbkdf2"
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/crypto/argon2"
)

// TestPasswordStorage checks what is stored for a password: a salted hash from
// a password hash function, never the password, and a different salt for each
// user. The access file is the database, so anything stored there is what
// someone who can read the file learns.
func TestPasswordStorage(t *testing.T) {
	const password = "correct horse battery staple"
	for _, method := range []string{"argon2id", "pbkdf2"} {
		a := &Access{AuthType: "basic", Encryption: method}
		if !a.UpdateAccess("alice", password) || !a.UpdateAccess("bob", password) {
			t.Fatalf("%s: could not add users", method)
		}
		alice, bob := a.Map["alice"], a.Map["bob"]
		if len(alice.Salt) != 32 || len(alice.Key) != 32 {
			t.Errorf("%s: expected a 32 byte salt and a 32 byte key, got %d and %d", method, len(alice.Salt), len(alice.Key))
		}
		if bytes.Equal(alice.Salt, bob.Salt) || bytes.Equal(alice.Key, bob.Key) {
			t.Errorf("%s: expected two users with one password to have different salts and keys", method)
		}
		if bytes.Contains(alice.Key, []byte(password)) || bytes.Contains(alice.Salt, []byte(password)) {
			t.Errorf("%s: the stored value contains the password", method)
		}
		if !a.Login("alice", password) || a.Login("alice", "wrong") || a.Login("alice", "") || a.Login("nobody", password) {
			t.Errorf("%s: expected only the right password to log alice in", method)
		}
		// Neither file format carries the password.
		dir := t.TempDir()
		for _, name := range []string{"access.toml", "access.json"} {
			p := filepath.Join(dir, name)
			if err := a.DumpAccess(p); err != nil {
				t.Fatal(err)
			}
			src, _ := os.ReadFile(p)
			if strings.Contains(string(src), password) {
				t.Errorf("%s %s: the access file contains the password", method, name)
			}
			again, err := LoadAccess(p)
			if err != nil || !again.Login("alice", password) || again.Login("alice", "wrong") {
				t.Errorf("%s %s: expected a dump and a load to keep the login working, got %v", method, name, err)
			}
			if info, _ := os.Stat(p); info.Mode().Perm() != 0o600 {
				t.Errorf("%s %s: expected the access file to be mode 0600, got %v", method, name, info.Mode().Perm())
			}
		}
	}
}

// TestPBKDF2Parameters pins what pbkdf2 uses: the standard library's
// crypto/pbkdf2 with HMAC-SHA-256 and 600000 iterations, which OWASP's Password
// Storage Cheat Sheet recommends and gives as the choice when FIPS-140 is
// required (read 2026-12-01). It used SHA-1 and 4097 iterations before.
func TestPBKDF2Parameters(t *testing.T) {
	a := &Access{Encryption: "pbkdf2"}
	if !a.UpdateAccess("alice", "secret") {
		t.Fatal("could not add a user")
	}
	u := a.Map["alice"]
	want, err := pbkdf2.Key(sha256.New, "secret", u.Salt, 600000, 32)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(u.Key, want) {
		t.Errorf("expected pbkdf2 with HMAC-SHA-256 and 600000 iterations")
	}
}

// TestArgon2idParameters pins what argon2id uses: 46 MiB (47104 KiB) of
// memory, 1 iteration and 1 thread, the first of the minimum configurations
// OWASP's Password Storage Cheat Sheet lists (read 2026-12-01). It used 64 MiB,
// 1 iteration and 4 threads before, which is not one of them.
func TestArgon2idParameters(t *testing.T) {
	a := &Access{Encryption: "argon2id"}
	if !a.UpdateAccess("alice", "secret") {
		t.Fatal("could not add a user")
	}
	u := a.Map["alice"]
	want := argon2.IDKey([]byte("secret"), u.Salt, 1, 47104, 1, 32)
	if !bytes.Equal(u.Key, want) {
		t.Errorf("expected argon2id with 47104 KiB of memory, 1 iteration and 1 thread")
	}
}

// TestRetiredEncryption checks the methods that never protected a password are
// refused: sha512 stored the password in the clear and md5 is unsalted. Nothing
// can be set with them, nothing logs in with them, and an access file that
// names one does not load (exit 78) and says what to do.
func TestRetiredEncryption(t *testing.T) {
	for _, method := range []string{"md5", "sha512", "rot13"} {
		a := &Access{Encryption: method}
		if a.UpdateAccess("alice", "secret") {
			t.Errorf("%s: expected UpdateAccess to refuse", method)
		}
		a.Map = map[string]*Secrets{"alice": {Salt: []byte("salt"), Key: []byte("secret")}}
		if a.Login("alice", "secret") {
			t.Errorf("%s: expected Login to refuse, even for a stored value that matches", method)
		}
	}
	dir := t.TempDir()
	for _, method := range []string{"md5", "sha512"} {
		p := writeTemp(t, dir, method+".toml", "auth_type = \"basic\"\nencryption = \""+method+"\"\n")
		_, err := LoadAccess(p)
		if err == nil || ExitCode(err) != 78 || !strings.Contains(err.Error(), "argon2id") || !strings.Contains(err.Error(), "webaccess update") {
			t.Errorf("%s: expected a config error that says to use argon2id and webaccess update, got %v", method, err)
		}
	}
	for _, method := range []string{"", "argon2id", "pbkdf2"} {
		if err := (&Access{Encryption: method}).Validate(); err != nil {
			t.Errorf("%q: expected it to be valid, got %v", method, err)
		}
	}
}

// protectedHandler returns an access handler in front of a handler that says
// it was reached, and a pointer to whether it was.
func protectedHandler(routes ...string) (http.Handler, *bool) {
	a := &Access{AuthType: "basic", Encryption: "argon2id", AuthName: "test", Routes: routes}
	a.UpdateAccess("alice", "secret")
	reached := false
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { reached = true; fmt.Fprint(w, "ok") })
	return a.Handler(next), &reached
}

// TestAccessWithoutRoutesProtectsEverything checks an access configuration
// that lists no routes protects every path, as the documentation says. It used
// to protect nothing.
func TestAccessWithoutRoutesProtectsEverything(t *testing.T) {
	for _, target := range []string{"/", "/index.html", "/anything/at/all"} {
		h, reached := protectedHandler()
		if rec := do(h, "GET", target, nil); rec.Code != 401 || *reached {
			t.Errorf("%s: expected 401 without a login and the handler not reached, got %d reached=%t", target, rec.Code, *reached)
		}
		h, reached = protectedHandler()
		req := httptest.NewRequest("GET", target, nil)
		req.SetBasicAuth("alice", "secret")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != 200 || !*reached {
			t.Errorf("%s: expected a good login through, got %d reached=%t", target, rec.Code, *reached)
		}
	}
}

// TestAccessRoutesMatchTheCleanPath checks a protected route cannot be reached
// by a path that is the same file once cleaned. The file server cleans the
// path after the login check, so /public/../private/x serves /private/x.
func TestAccessRoutesMatchTheCleanPath(t *testing.T) {
	refused := []string{
		"/private/x", "/private/", "/private",
		"/public/../private/x", "/./private/x", "//private/x", "/private/../private/x",
		"/private/./x", "/%2e%2e/private/x", "/public/%2e%2e/private/x", "/a/b/../../private/x",
	}
	for _, target := range refused {
		h, reached := protectedHandler("/private/")
		rec := do(h, "GET", target, nil)
		if rec.Code != 401 || *reached {
			t.Errorf("%s: expected 401 and the handler not reached, got %d reached=%t", target, rec.Code, *reached)
		}
	}
	for _, target := range []string{"/public/x", "/privatefoo/x", "/", "/private-notes", "/public/../public/x"} {
		h, reached := protectedHandler("/private/")
		rec := do(h, "GET", target, nil)
		if rec.Code != 200 || !*reached {
			t.Errorf("%s: expected an unprotected path to be served, got %d reached=%t", target, rec.Code, *reached)
		}
	}
	// A route written without its trailing slash covers the same paths.
	h, reached := protectedHandler("/private")
	if rec := do(h, "GET", "/private/x", nil); rec.Code != 401 || *reached {
		t.Errorf("route without a slash: expected /private/x to be protected, got %d", rec.Code)
	}
	h, reached = protectedHandler("/private")
	if rec := do(h, "GET", "/privatefoo", nil); rec.Code != 200 || !*reached {
		t.Errorf("route without a slash: expected /privatefoo not to be protected, got %d", rec.Code)
	}
}

// TestRunProtectsTheCleanPath checks the same through the running server, with
// a client that sends the path as written.
func TestRunProtectsTheCleanPath(t *testing.T) {
	root := t.TempDir()
	for name, body := range map[string]string{"private/secret.txt": "secret", "public/x.txt": "x"} {
		p := filepath.Join(root, filepath.FromSlash(name))
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, []byte(body), 0o644)
	}
	a := &Access{AuthType: "basic", Encryption: "argon2id", AuthName: "test", Routes: []string{"/private/"}}
	a.UpdateAccess("alice", "secret")
	base := runServer(t, &WebService{DocRoot: root, Access: a})
	for _, target := range []string{"/private/secret.txt", "/public/../private/secret.txt", "/./private/secret.txt"} {
		req, _ := http.NewRequest("GET", base+target, nil)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != 401 {
			t.Errorf("%s: expected 401 without a login, got %d", target, resp.StatusCode)
		}
	}
}
