package wsfn

import (
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"fmt"
	"strconv"
	"strings"

	"golang.org/x/crypto/argon2"
)

//
// How a password is stored follows OWASP's Password Storage Cheat Sheet
// (https://cheatsheetseries.owasp.org/cheatsheets/Password_Storage_Cheat_Sheet.html,
// read 2026-12-01): Argon2id first, and PBKDF2 with HMAC-SHA-256 where FIPS-140
// is required, with the numbers that page gives. Each stored hash is a string
// that carries its own algorithm and parameters, in the PHC string format the
// page suggests:
//
//	$argon2id$v=19$m=47104,t=1,p=1$SALT$KEY
//	$pbkdf2-sha256$i=600000$SALT$KEY
//
// with SALT and KEY in standard base64 without padding. A password is checked
// with the parameters written in its own hash, so the defaults below can be
// raised later without locking anyone out, and one file can hold both.
//

const (
	// EncryptionArgon2id is the default way a password is stored: Argon2id with
	// 46 MiB (47104 KiB) of memory, 1 iteration, 1 degree of parallelism and a
	// 32 byte key, the first of the minimum configurations OWASP lists. The Go
	// standard library has no Argon2, so it comes from golang.org/x/crypto.
	EncryptionArgon2id = "argon2id"
	// EncryptionPBKDF2 is the alternative, for places that need a FIPS-140
	// validated function: PBKDF2 with HMAC-SHA-256, 600000 iterations and a 32
	// byte key, from the standard library's crypto/pbkdf2.
	EncryptionPBKDF2 = "pbkdf2"

	// argon2Memory is the Argon2id memory cost in KiB (46 MiB).
	argon2Memory = 47104
	// argon2Time is the Argon2id number of iterations.
	argon2Time = 1
	// argon2Threads is the Argon2id degree of parallelism.
	argon2Threads = 1
	// pbkdf2Iterations is OWASP's iteration count for PBKDF2-HMAC-SHA256.
	pbkdf2Iterations = 600000

	// saltLength and keyLength are the sizes of what a new hash stores, in bytes.
	saltLength = 16
	keyLength  = 32

	// The most a stored hash may ask the server to spend. The access file is
	// the administrator's, but a hash that asks for gigabytes of memory or
	// hours of CPU is a mistake or an attack, so it is refused, not honoured.
	maxArgon2Memory     = 1 << 20 // KiB: 1 GiB
	maxArgon2Time       = 64
	maxArgon2Threads    = 64
	maxPBKDF2Iterations = 10000000
	minSaltLength       = 8
	maxSaltLength       = 64
	minKeyLength        = 16
	maxKeyLength        = 64
)

// b64 writes salts and keys in a stored hash: standard base64 with no padding,
// as the PHC string format has it.
var b64 = base64.RawStdEncoding

// parsedHash is a stored hash taken apart.
type parsedHash struct {
	// method is the algorithm as written: argon2id or pbkdf2-sha256.
	method string
	// memory (KiB), time and threads are the Argon2id parameters.
	memory  uint32
	time    uint32
	threads uint8
	// iterations is the PBKDF2 iteration count.
	iterations int
	// salt and key are the decoded salt and key.
	salt, key []byte
}

// parseParams reads "k=v,k=v" into a map, refusing a repeated key or a value
// that is not a number.
func parseParams(s string) (map[string]uint64, error) {
	params := map[string]uint64{}
	for _, item := range strings.Split(s, ",") {
		k, v, ok := strings.Cut(item, "=")
		if !ok || k == "" {
			return nil, fmt.Errorf("parameter %q is not name=number", item)
		}
		n, err := strconv.ParseUint(v, 10, 32)
		if err != nil {
			return nil, fmt.Errorf("parameter %q is not a number", item)
		}
		if _, dup := params[k]; dup {
			return nil, fmt.Errorf("parameter %q is given twice", k)
		}
		params[k] = n
	}
	return params, nil
}

// decodeSaltAndKey decodes the last two fields of a hash and checks their
// lengths.
func decodeSaltAndKey(saltField, keyField string) (salt, key []byte, err error) {
	if salt, err = b64.DecodeString(saltField); err != nil {
		return nil, nil, fmt.Errorf("the salt is not base64: %w", err)
	}
	if key, err = b64.DecodeString(keyField); err != nil {
		return nil, nil, fmt.Errorf("the key is not base64: %w", err)
	}
	if len(salt) < minSaltLength || len(salt) > maxSaltLength {
		return nil, nil, fmt.Errorf("the salt is %d bytes, expected %d to %d", len(salt), minSaltLength, maxSaltLength)
	}
	if len(key) < minKeyLength || len(key) > maxKeyLength {
		return nil, nil, fmt.Errorf("the key is %d bytes, expected %d to %d", len(key), minKeyLength, maxKeyLength)
	}
	return salt, key, nil
}

// parseHash takes a stored hash apart, refusing anything it cannot read and
// anything that asks for more than the limits above.
//
// @param h {string} a stored hash, $argon2id$... or $pbkdf2-sha256$...
// @returns {parsedHash} the algorithm, parameters, salt and key
// @returns {error} what is wrong with the hash
// @example
//
//	p, err := parseHash("$pbkdf2-sha256$i=600000$c2FsdHNhbHQ$a2V5a2V5a2V5a2V5a2V5")
func parseHash(h string) (parsedHash, error) {
	var p parsedHash
	parts := strings.Split(h, "$")
	if len(parts) < 2 || parts[0] != "" {
		return p, fmt.Errorf("not a hash: it should start with $algorithm$")
	}
	p.method = parts[1]
	switch p.method {
	case "argon2id":
		if len(parts) != 6 {
			return p, fmt.Errorf("an argon2id hash has $argon2id$v=19$m=,t=,p=$salt$key")
		}
		if parts[2] != "v=19" {
			return p, fmt.Errorf("argon2id version %q is not supported, only v=19", parts[2])
		}
		params, err := parseParams(parts[3])
		if err != nil {
			return p, err
		}
		m, t, th := params["m"], params["t"], params["p"]
		if len(params) != 3 || m == 0 || t == 0 || th == 0 {
			return p, fmt.Errorf("an argon2id hash needs exactly m, t and p, each at least 1")
		}
		if m > maxArgon2Memory || t > maxArgon2Time || th > maxArgon2Threads {
			return p, fmt.Errorf("argon2id parameters m=%d,t=%d,p=%d are over the limits (m %d, t %d, p %d)", m, t, th, maxArgon2Memory, maxArgon2Time, maxArgon2Threads)
		}
		p.memory, p.time, p.threads = uint32(m), uint32(t), uint8(th)
		var salt, key []byte
		if salt, key, err = decodeSaltAndKey(parts[4], parts[5]); err != nil {
			return p, err
		}
		p.salt, p.key = salt, key
	case "pbkdf2-sha256":
		if len(parts) != 5 {
			return p, fmt.Errorf("a pbkdf2-sha256 hash has $pbkdf2-sha256$i=$salt$key")
		}
		params, err := parseParams(parts[2])
		if err != nil {
			return p, err
		}
		i := params["i"]
		if len(params) != 1 || i == 0 {
			return p, fmt.Errorf("a pbkdf2-sha256 hash needs i, at least 1")
		}
		if i > maxPBKDF2Iterations {
			return p, fmt.Errorf("pbkdf2 iterations %d are over the limit %d", i, maxPBKDF2Iterations)
		}
		p.iterations = int(i)
		var salt, key []byte
		if salt, key, err = decodeSaltAndKey(parts[3], parts[4]); err != nil {
			return p, err
		}
		p.salt, p.key = salt, key
	default:
		return p, fmt.Errorf("the algorithm %q is not supported (argon2id and pbkdf2-sha256 are)", p.method)
	}
	return p, nil
}

// derive computes the key a password gives under a hash's own algorithm and
// parameters, with a key of the length the hash holds.
func (p parsedHash) derive(password string) ([]byte, error) {
	switch p.method {
	case "argon2id":
		return argon2.IDKey([]byte(password), p.salt, p.time, p.memory, p.threads, uint32(len(p.key))), nil
	case "pbkdf2-sha256":
		return pbkdf2.Key(sha256.New, password, p.salt, p.iterations, len(p.key))
	}
	return nil, fmt.Errorf("the algorithm %q is not supported", p.method)
}

// newHash hashes a password with the current settings for an encryption
// (argon2id or pbkdf2; "" is argon2id) and a new random salt, and returns the
// stored form. It fails for an encryption this version does not support,
// including md5 and sha512, which earlier versions offered: sha512 stored the
// password in the clear and md5 was not salted.
//
// @param encryption {string} argon2id, pbkdf2 or ""
// @param password {string} the password
// @returns {string} the hash to store
// @returns {error} an error for an unsupported encryption or a failure to get random bytes
// @example
//
//	hash, err := newHash("argon2id", "secret")
func newHash(encryption, password string) (string, error) {
	salt := make([]byte, saltLength)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	switch encryption {
	case "", EncryptionArgon2id:
		p := parsedHash{method: "argon2id", memory: argon2Memory, time: argon2Time, threads: argon2Threads, salt: salt, key: make([]byte, keyLength)}
		key, err := p.derive(password)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("$argon2id$v=19$m=%d,t=%d,p=%d$%s$%s", argon2Memory, argon2Time, argon2Threads, b64.EncodeToString(salt), b64.EncodeToString(key)), nil
	case EncryptionPBKDF2:
		p := parsedHash{method: "pbkdf2-sha256", iterations: pbkdf2Iterations, salt: salt, key: make([]byte, keyLength)}
		key, err := p.derive(password)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("$pbkdf2-sha256$i=%d$%s$%s", pbkdf2Iterations, b64.EncodeToString(salt), b64.EncodeToString(key)), nil
	}
	return "", fmt.Errorf("the encryption %q is not supported (argon2id and pbkdf2 are)", encryption)
}

// verifyHash reports whether a password matches a stored hash, using the
// algorithm and parameters written in the hash and a constant-time comparison.
// A hash it cannot read, or that asks for more than the limits, matches nothing.
//
// @param stored {string} a stored hash
// @param password {string} the password offered
// @returns {bool} true only if the password gives the stored key
// @example
//
//	if verifyHash(user.Hash, password) { ... }
func verifyHash(stored, password string) bool {
	p, err := parseHash(stored)
	if err != nil {
		return false
	}
	key, err := p.derive(password)
	if err != nil {
		return false
	}
	return subtle.ConstantTimeCompare(key, p.key) == 1
}

// hashNeedsRehash reports whether a stored hash was made with other settings
// than newHash uses now for an encryption: another algorithm, other
// parameters, or a salt or key of another length. A hash that cannot be read
// has nothing to re-hash and reports false.
func hashNeedsRehash(stored, encryption string) bool {
	p, err := parseHash(stored)
	if err != nil {
		return false
	}
	switch encryption {
	case "", EncryptionArgon2id:
		return p.method != "argon2id" || p.memory != argon2Memory || p.time != argon2Time || p.threads != argon2Threads ||
			len(p.salt) != saltLength || len(p.key) != keyLength
	case EncryptionPBKDF2:
		return p.method != "pbkdf2-sha256" || p.iterations != pbkdf2Iterations || len(p.salt) != saltLength || len(p.key) != keyLength
	}
	return false
}
