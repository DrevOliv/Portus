// Package auth handles admin credentials: hashing and verifying the password.
// Login/session handling is added later; for now this is what the setup wizard
// needs to store an admin password securely.
package auth

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"fmt"
	"strings"

	"golang.org/x/crypto/scrypt"
)

// scrypt cost parameters. These are fixed so any stored hash can be re-verified.
const (
	scryptN   = 16384 // CPU/memory cost
	scryptR   = 8     // block size
	scryptP   = 1     // parallelization
	keyLen    = 64    // derived key length in bytes
	saltBytes = 16
)

// Hash derives a scrypt hash of password and returns it in a self-describing
// string that also stores the salt and parameters:
//
//	scrypt$N$r$p$<base64-salt>$<base64-hash>
//
// Storing the parameters with the hash means Verify never has to guess them.
func Hash(password string) (string, error) {
	salt := make([]byte, saltBytes)
	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("generating salt: %w", err)
	}

	dk, err := scrypt.Key([]byte(password), salt, scryptN, scryptR, scryptP, keyLen)
	if err != nil {
		return "", fmt.Errorf("hashing password: %w", err)
	}

	return fmt.Sprintf("scrypt$%d$%d$%d$%s$%s",
		scryptN, scryptR, scryptP,
		base64.RawStdEncoding.EncodeToString(salt),
		base64.RawStdEncoding.EncodeToString(dk),
	), nil
}

// Verify reports whether password matches a hash produced by Hash. It uses a
// constant-time comparison so it can't leak information via timing.
func Verify(password, encoded string) (bool, error) {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[0] != "scrypt" {
		return false, fmt.Errorf("malformed password hash")
	}

	var n, r, p int
	if _, err := fmt.Sscanf(parts[1]+" "+parts[2]+" "+parts[3], "%d %d %d", &n, &r, &p); err != nil {
		return false, fmt.Errorf("malformed hash parameters: %w", err)
	}
	salt, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil {
		return false, fmt.Errorf("decoding salt: %w", err)
	}
	want, err := base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil {
		return false, fmt.Errorf("decoding hash: %w", err)
	}

	got, err := scrypt.Key([]byte(password), salt, n, r, p, len(want))
	if err != nil {
		return false, err
	}
	return subtle.ConstantTimeCompare(got, want) == 1, nil
}
