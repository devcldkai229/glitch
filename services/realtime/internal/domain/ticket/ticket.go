// Package ticket holds the one-time WS ticket value (event-backbone §4).
package ticket

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"time"

	"github.com/google/uuid"
)

// rawBytes is the ticket entropy: 256 bits, never guessable within its TTL.
const rawBytes = 32

// ErrMalformed rejects tickets that cannot have been issued by New.
var ErrMalformed = errors.New("ticket: malformed")

// Ticket is what the store keeps under the ticket hash; the raw value is never stored.
type Ticket struct {
	UserID   uuid.UUID `json:"user_id"`
	TokenExp time.Time `json:"token_exp"`
}

// New returns a raw ticket for the client and the hash used as the store key.
func New() (raw, hash string, err error) {
	b := make([]byte, rawBytes)
	if _, err := rand.Read(b); err != nil {
		return "", "", err
	}
	raw = base64.RawURLEncoding.EncodeToString(b)
	return raw, Hash(raw), nil
}

// Hash maps a raw ticket to its store key (sha256 hex). Call Validate first on client input.
func Hash(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

// Validate rejects inputs that are not base64url of rawBytes, before any Redis call.
func Validate(raw string) error {
	if len(raw) != base64.RawURLEncoding.EncodedLen(rawBytes) {
		return ErrMalformed
	}
	if _, err := base64.RawURLEncoding.DecodeString(raw); err != nil {
		return ErrMalformed
	}
	return nil
}
