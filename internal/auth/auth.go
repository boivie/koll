// Package auth makes and checks the secrets Koll hands out: agent API tokens,
// one-time sign-in link tokens and browser session tokens. Only a secret's
// hash is ever stored.
package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
)

// TokenPrefix starts every API token, so a leaked one is recognisable (secret
// scanners, logs) and cannot be mistaken for a session or a link.
const TokenPrefix = "koll_"

// NewSecret is 32 bytes from crypto/rand in unpadded base64url, safe in a URL
// path, a cookie and a header.
func NewSecret() (string, error) {
	var b [32]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", fmt.Errorf("random: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(b[:]), nil
}

// NewToken is a new API token: TokenPrefix and a secret.
func NewToken() (string, error) {
	s, err := NewSecret()
	if err != nil {
		return "", err
	}
	return TokenPrefix + s, nil
}

// Hash is what is stored for a secret: its SHA-256 in hex. A secret has 256
// bits of entropy, so a fast unsalted hash is enough; lookups are by hash, so
// comparing never depends on how much of a guess matches.
func Hash(secret string) string {
	sum := sha256.Sum256([]byte(secret))
	return hex.EncodeToString(sum[:])
}
