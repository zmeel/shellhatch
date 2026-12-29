// Package secret creates random values and compares them by their hash. The
// server keeps only hashes, so its memory never holds a usable secret.
package secret

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
)

// Hash is what the server remembers of a secret.
type Hash [sha256.Size]byte

// New returns 256 random bits as text. rand.Read never fails: the program
// stops if the system has no randomness.
func New() string {
	random := make([]byte, 32)
	rand.Read(random)
	return base64.RawURLEncoding.EncodeToString(random)
}

// HashOf returns the hash of a secret.
func HashOf(value string) Hash {
	return sha256.Sum256([]byte(value))
}

// Matches compares without leaking through timing how much was right.
func (h Hash) Matches(value string) bool {
	other := HashOf(value)
	return subtle.ConstantTimeCompare(h[:], other[:]) == 1
}
