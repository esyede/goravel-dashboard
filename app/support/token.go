package support

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"

	"github.com/goravel/framework/support/carbon"
)

// GenerateToken returns a raw hex token (32 random bytes) and its SHA-256 hash (I5).
func GenerateToken() (string, string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", "", fmt.Errorf("generate token: %w", err)
	}

	raw := hex.EncodeToString(buf)

	return raw, HashToken(raw), nil
}

// HashToken returns the SHA-256 hex digest that is stored at rest (I5).
func HashToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))

	return hex.EncodeToString(sum[:])
}

// TokenExpired reports whether the token expiry has passed (I5).
func TokenExpired(expiresAt *carbon.DateTime) bool {
	if expiresAt == nil {
		return true
	}

	return expiresAt.Lt(carbon.Now())
}
