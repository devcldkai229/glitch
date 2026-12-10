// Package secretbox seals small secrets (TOTP seeds) with AES-256-GCM under a
// key read from a file outside the repo (AUTH_OPS_MFA_KEY_FILE). The sealed
// form is version byte ‖ nonce ‖ ciphertext; the additional data binds a
// sealed value to its row, so a ciphertext copied to another row fails to open.
package secretbox

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"strings"
)

const version = 1

// ErrOpen means the value does not open with this key and binding.
var ErrOpen = errors.New("secretbox: cannot open")

// Box seals and opens values, and MACs values that are only compared.
type Box struct {
	aead   cipher.AEAD
	macKey []byte
}

// New builds a Box from a 32-byte key.
func New(key []byte) (*Box, error) {
	if len(key) != 32 {
		return nil, errors.New("secretbox: key must be 32 bytes")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	// A separate key for MAC, derived so the AEAD key is never reused raw.
	d := hmac.New(sha256.New, key)
	d.Write([]byte("glitch-ops-mac-key-v1"))
	return &Box{aead: aead, macKey: d.Sum(nil)}, nil
}

// MAC is HMAC-SHA256 of msg under the derived MAC key. Recovery codes are
// stored this way: a dump of the table cannot be brute-forced without the key.
func (b *Box) MAC(msg []byte) []byte {
	m := hmac.New(sha256.New, b.macKey)
	m.Write(msg)
	return m.Sum(nil)
}

// FromFile reads the key file: 32 raw bytes, or 64 hex / 44 base64
// characters (tools/auth-keygen writes base64). The key is never logged.
func FromFile(path string) (*Box, error) {
	if strings.TrimSpace(path) == "" {
		return nil, errors.New("secretbox: key file is required")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("secretbox: read key file: %w", err)
	}
	if len(raw) == 32 {
		return New(raw)
	}
	s := strings.TrimSpace(string(raw))
	if k, err := hex.DecodeString(s); err == nil && len(k) == 32 {
		return New(k)
	}
	if k, err := base64.StdEncoding.DecodeString(s); err == nil && len(k) == 32 {
		return New(k)
	}
	return nil, errors.New("secretbox: key file must hold 32 bytes (raw, hex or base64)")
}

// Seal encrypts plain, bound to aad.
func (b *Box) Seal(plain, aad []byte) ([]byte, error) {
	nonce := make([]byte, b.aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	out := append([]byte{version}, nonce...)
	return b.aead.Seal(out, nonce, plain, aad), nil
}

// Open decrypts a value sealed with aad.
func (b *Box) Open(sealed, aad []byte) ([]byte, error) {
	n := b.aead.NonceSize()
	if len(sealed) < 1+n+b.aead.Overhead() || sealed[0] != version {
		return nil, ErrOpen
	}
	plain, err := b.aead.Open(nil, sealed[1:1+n], sealed[1+n:], aad)
	if err != nil {
		return nil, ErrOpen
	}
	return plain, nil
}
