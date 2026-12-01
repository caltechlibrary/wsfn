package wsfn

import (
	"bytes"
	"crypto/pbkdf2"
	"crypto/sha256"
	"fmt"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/crypto/argon2"
)

// argon2Hash writes an Argon2id hash with the given parameters, for tests that
// need a hash made with settings other than the current ones.
func argon2Hash(password string, memory, time uint32, threads uint8, salt []byte) string {
	key := argon2.IDKey([]byte(password), salt, time, memory, threads, 32)
	return fmt.Sprintf("$argon2id$v=19$m=%d,t=%d,p=%d$%s$%s", memory, time, threads, b64.EncodeToString(salt), b64.EncodeToString(key))
}

// pbkdf2Hash writes a PBKDF2-HMAC-SHA-256 hash with the given iterations.
func pbkdf2Hash(password string, iterations int, salt []byte) string {
	key, _ := pbkdf2.Key(sha256.New, password, salt, iterations, 32)
	return fmt.Sprintf("$pbkdf2-sha256$i=%d$%s$%s", iterations, b64.EncodeToString(salt), b64.EncodeToString(key))
}

// TestPasswordStorage checks what is stored for a password: one self-describing
// hash string (algorithm, parameters, salt, key), never the password, with a
// different salt for each user. The access file is the database, so anything
// stored there is what someone who can read the file learns.
func TestPasswordStorage(t *testing.T) {
	const password = "correct horse battery staple"
	prefixes := map[string]string{
		"argon2id": "$argon2id$v=19$m=47104,t=1,p=1$",
		"pbkdf2":   "$pbkdf2-sha256$i=600000$",
	}
	for method, prefix := range prefixes {
		a := &Access{AuthType: "basic", Encryption: method}
		if !a.UpdateAccess("alice", password) || !a.UpdateAccess("bob", password) {
			t.Fatalf("%s: could not add users", method)
		}
		alice, bob := a.Map["alice"].Hash, a.Map["bob"].Hash
		if !strings.HasPrefix(alice, prefix) {
			t.Errorf("%s: expected the hash to start %q, got %q", method, prefix, alice)
		}
		if alice == bob {
			t.Errorf("%s: expected two users with one password to have different hashes (salts)", method)
		}
		if strings.Contains(alice, password) || strings.Contains(alice, b64.EncodeToString([]byte(password))) {
			t.Errorf("%s: the stored value contains the password", method)
		}
		if !a.Login("alice", password) || a.Login("alice", "wrong") || a.Login("alice", "") || a.Login("nobody", password) {
			t.Errorf("%s: expected only the right password to log alice in", method)
		}
		if a.NeedsRehash("alice") {
			t.Errorf("%s: expected a hash made with the current settings not to need re-hashing", method)
		}
		// Neither file format carries the password, and both keep the login.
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

// TestPasswordParameters pins the parameters new hashes use, and checks the
// stored key is what those parameters give. Argon2id: 46 MiB (47104 KiB), 1
// iteration, 1 thread, the first of the minimum configurations OWASP's
// Password Storage Cheat Sheet lists. PBKDF2: HMAC-SHA-256 with 600000
// iterations, which that page recommends and gives as the FIPS-140 choice.
func TestPasswordParameters(t *testing.T) {
	a := &Access{Encryption: "argon2id"}
	a.UpdateAccess("alice", "secret")
	p, err := parseHash(a.Map["alice"].Hash)
	if err != nil || p.method != "argon2id" || p.memory != 47104 || p.time != 1 || p.threads != 1 || len(p.salt) != 16 || len(p.key) != 32 {
		t.Fatalf("expected argon2id with 47104 KiB, 1 iteration, 1 thread, a 16 byte salt and a 32 byte key, got %+v (%v)", p, err)
	}
	if want := argon2.IDKey([]byte("secret"), p.salt, 1, 47104, 1, 32); !bytes.Equal(p.key, want) {
		t.Errorf("expected the stored key to be what Argon2id gives")
	}

	a = &Access{Encryption: "pbkdf2"}
	a.UpdateAccess("alice", "secret")
	p, err = parseHash(a.Map["alice"].Hash)
	if err != nil || p.method != "pbkdf2-sha256" || p.iterations != 600000 || len(p.salt) != 16 || len(p.key) != 32 {
		t.Fatalf("expected pbkdf2-sha256 with 600000 iterations, a 16 byte salt and a 32 byte key, got %+v (%v)", p, err)
	}
	if want, _ := pbkdf2.Key(sha256.New, "secret", p.salt, 600000, 32); !bytes.Equal(p.key, want) {
		t.Errorf("expected the stored key to be what PBKDF2-HMAC-SHA-256 gives")
	}
}

// TestOlderHashesStillLogIn checks a hash made with other parameters verifies
// with the parameters written in it, and says it needs re-hashing: raising the
// defaults later must not lock anyone out, and a file may mix algorithms.
func TestOlderHashesStillLogIn(t *testing.T) {
	salt := []byte("0123456789abcdef")
	a := &Access{Encryption: "argon2id", Map: map[string]*Secrets{
		"oldargon":  {Hash: argon2Hash("pw1", 19456, 2, 1, salt)}, // another of OWASP's configurations
		"threads":   {Hash: argon2Hash("pw2", 47104, 1, 4, salt)}, // what an earlier version used (and 64 MiB)
		"oldpbkdf2": {Hash: pbkdf2Hash("pw3", 100000, salt)},
		"mixed":     {Hash: pbkdf2Hash("pw4", 600000, salt)}, // current pbkdf2 in an argon2id file
	}}
	for user, password := range map[string]string{"oldargon": "pw1", "threads": "pw2", "oldpbkdf2": "pw3", "mixed": "pw4"} {
		if !a.Login(user, password) || a.Login(user, password+"x") {
			t.Errorf("%s: expected the right password only to log in", user)
		}
		if !a.NeedsRehash(user) {
			t.Errorf("%s: expected a hash with other settings than the current ones to need re-hashing", user)
		}
	}
	// With pbkdf2 as the file's encryption, the pbkdf2 hash is current.
	a.Encryption = "pbkdf2"
	if a.NeedsRehash("mixed") {
		t.Errorf("expected mixed's pbkdf2 hash to be current once the file's encryption is pbkdf2")
	}
	if a.NeedsRehash("nobody") {
		t.Errorf("expected no user to need nothing")
	}
}

// TestServerSaysWhenAHashIsOlder checks a successful login with a hash made
// with older settings is logged once for that user, saying to run webaccess
// update, and a current hash is not. The server cannot re-hash at login (it
// does not write the access file), so this is how the operator learns.
func TestServerSaysWhenAHashIsOlder(t *testing.T) {
	salt := []byte("0123456789abcdef")
	// Each handler gets its own Access: what has been reported is remembered
	// on the Access, so one shared by two handlers reports only for the first.
	fresh := func() *Access {
		a := &Access{AuthType: "basic", Encryption: "argon2id", AuthName: "t", Map: map[string]*Secrets{"alice": {Hash: argon2Hash("pw", 19456, 2, 1, salt)}}}
		a.UpdateAccess("bob", "pw")
		return a
	}
	var logged bytes.Buffer
	log.SetOutput(&logged)
	defer log.SetOutput(os.Stderr)
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {})
	for name, h := range map[string]http.Handler{"Handler": fresh().Handler(next), "AccessHandler": AccessHandler(next, fresh())} {
		logged.Reset()
		for i := 0; i < 3; i++ {
			for _, user := range []string{"alice", "bob"} {
				req := httptest.NewRequest("GET", "/x", nil)
				req.SetBasicAuth(user, "pw")
				if rec := httptest.NewRecorder(); func() int { h.ServeHTTP(rec, req); return rec.Code }() != 200 {
					t.Fatalf("%s: expected %s to log in", name, user)
				}
			}
		}
		out := logged.String()
		if strings.Count(out, "alice") != 1 || !strings.Contains(out, "webaccess update") {
			t.Errorf("%s: expected one log line naming alice and saying webaccess update, got %q", name, out)
		}
		if strings.Contains(out, "bob") || strings.Contains(out, "pw") && strings.Contains(out, "password pw") {
			t.Errorf("%s: expected nothing about bob and no password in the log, got %q", name, out)
		}
	}
}

// TestMalformedHashesDoNotLogIn checks a stored value that is not a hash this
// version can read never logs anyone in and never panics, including values
// that would make the server spend gigabytes of memory or hours of CPU.
func TestMalformedHashesDoNotLogIn(t *testing.T) {
	salt := []byte("0123456789abcdef")
	good := argon2Hash("pw", 47104, 1, 1, salt)
	bad := []string{
		"", "pw", "$", "$$$$$", "$argon2id$", "$argon2id$v=19$", "$argon2id$v=19$m=1,t=1,p=1$",
		strings.Replace(good, "v=19", "v=16", 1),                  // another version
		strings.Replace(good, "$argon2id$", "$argon2i$", 1),       // not the id variant
		strings.Replace(good, "$argon2id$", "$md5$", 1),           // a retired algorithm
		strings.Replace(good, "m=47104", "m=notanumber", 1),       // a parameter that is not a number
		strings.Replace(good, "m=47104,t=1,p=1", "t=1,p=1", 1),    // a parameter missing
		strings.Replace(good, "m=47104", "m=4194304", 1),          // 4 GiB: over the limit
		strings.Replace(good, "t=1", "t=1000000", 1),              // a million passes
		strings.Replace(good, "p=1", "p=1000", 1),                 // more threads than there are
		strings.Replace(good, "$"+b64.EncodeToString(salt)+"$", "$!!!$", 1), // not base64
		strings.Replace(good, "$"+b64.EncodeToString(salt)+"$", "$AAAA$", 1), // a 3 byte salt
		pbkdf2Hash("pw", 100000000, salt),                         // a hundred million iterations
		pbkdf2Hash("pw", 0, salt),
		strings.Replace(pbkdf2Hash("pw", 1000, salt), "pbkdf2-sha256", "pbkdf2-md5", 1),
		good + "$extra",
	}
	for _, h := range bad {
		a := &Access{Map: map[string]*Secrets{"alice": {Hash: h}}}
		if a.Login("alice", "pw") {
			t.Errorf("expected %q not to log anyone in", h)
		}
		if a.NeedsRehash("alice") {
			t.Errorf("expected %q to need nothing: it cannot be read, so there is nothing to re-hash", h)
		}
	}
}

// TestAccessFileOfTheOldFormat checks an access file written by an earlier
// version (a salt and a key for each user, no hash) is refused when it loads
// (exit 78), naming the user and saying to set each password again.
func TestAccessFileOfTheOldFormat(t *testing.T) {
	dir := t.TempDir()
	old := writeTemp(t, dir, "old.toml", "auth_type = \"basic\"\nencryption = \"argon2id\"\n[access.alice]\nsalt = [1, 2, 3]\nkey = [4, 5, 6]\n")
	_, err := LoadAccess(old)
	if err == nil || ExitCode(err) != 78 || !strings.Contains(err.Error(), "alice") || !strings.Contains(err.Error(), "webaccess update") {
		t.Errorf("expected a config error naming alice and saying to use webaccess update, got %v", err)
	}
	unreadable := writeTemp(t, dir, "bad.toml", "auth_type = \"basic\"\n[access.bob]\nhash = \"not a hash\"\n")
	if _, err := LoadAccess(unreadable); err == nil || ExitCode(err) != 78 || !strings.Contains(err.Error(), "bob") {
		t.Errorf("expected a config error naming bob for a hash that cannot be read, got %v", err)
	}
	fine := writeTemp(t, dir, "fine.toml", "auth_type = \"basic\"\n")
	if _, err := LoadAccess(fine); err != nil {
		t.Errorf("expected an access file with no users to load, got %v", err)
	}
}

// TestRetiredEncryption checks the methods that never protected a password are
// refused: sha512 stored the password in the clear and md5 is unsalted. Nothing
// can be set with them, and an access file that names one does not load (exit
// 78) and says what to do.
func TestRetiredEncryption(t *testing.T) {
	for _, method := range []string{"md5", "sha512", "rot13"} {
		a := &Access{Encryption: method}
		if a.UpdateAccess("alice", "secret") {
			t.Errorf("%s: expected UpdateAccess to refuse", method)
		}
		if len(a.Map) != 0 {
			t.Errorf("%s: expected nothing to be stored, got %v", method, a.Map)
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
