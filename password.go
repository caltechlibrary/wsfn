package wsfn

import (
	"crypto/pbkdf2"
	"crypto/sha256"

	"golang.org/x/crypto/argon2"
)

//
// How a password is stored follows OWASP's Password Storage Cheat Sheet
// (https://cheatsheetseries.owasp.org/cheatsheets/Password_Storage_Cheat_Sheet.html,
// read 2026-12-01): Argon2id first, and PBKDF2 with HMAC-SHA-256 where FIPS-140
// is required. The numbers below are the ones that page gives.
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
)

// hashPassword derives the key stored for, or compared with, a password: a
// password hash function over the password and the user's own salt. An empty
// method is the default, argon2id. It is the one place a password becomes a
// key, so storing a password and checking one cannot drift apart. It reports
// false for a method this version does not support, including md5 and sha512,
// which earlier versions offered: sha512 stored the password in the clear and
// md5 was not salted, so neither is supported any more.
//
// @param method {string} the encryption of the access file: argon2id, pbkdf2 or ""
// @param password {string} the password
// @param salt {[]byte} the user's salt
// @returns {[]byte} the 32 byte key
// @returns {bool} false if the method is not supported or the key could not be derived
// @example
//
//	key, ok := hashPassword("argon2id", "secret", salt)
func hashPassword(method, password string, salt []byte) ([]byte, bool) {
	switch method {
	case "", EncryptionArgon2id:
		return argon2.IDKey([]byte(password), salt, argon2Time, argon2Memory, argon2Threads, 32), true
	case EncryptionPBKDF2:
		key, err := pbkdf2.Key(sha256.New, password, salt, pbkdf2Iterations, 32)
		if err != nil {
			return nil, false
		}
		return key, true
	}
	return nil, false
}
