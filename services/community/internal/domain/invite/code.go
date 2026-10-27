package invite

import (
	"crypto/rand"
	"crypto/sha256"
	"fmt"
	"math/big"
)

const (
	codeEntropyBytes = 16 // 128-bit
	codePrefixLen    = 4
	base62Alphabet   = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz"
)

// GenerateCode returns a raw base62 code, its SHA-256 hash, and a 4-char prefix (D6).
func GenerateCode() (raw string, hash []byte, prefix string, err error) {
	var buf [codeEntropyBytes]byte
	if _, err = rand.Read(buf[:]); err != nil {
		return "", nil, "", fmt.Errorf("invite: rand: %w", err)
	}
	raw = encodeBase62(buf[:])
	if len(raw) < codePrefixLen {
		return "", nil, "", fmt.Errorf("invite: code too short")
	}
	prefix = raw[:codePrefixLen]
	sum := sha256.Sum256([]byte(raw))
	hash = append([]byte(nil), sum[:]...)
	return raw, hash, prefix, nil
}

// HashCode returns SHA-256 of the raw invite code (UNIQUE(code_hash) lookup).
func HashCode(raw string) []byte {
	sum := sha256.Sum256([]byte(raw))
	return append([]byte(nil), sum[:]...)
}

func encodeBase62(b []byte) string {
	n := new(big.Int).SetBytes(b)
	if n.Sign() == 0 {
		return "0"
	}
	base := big.NewInt(62)
	zero := big.NewInt(0)
	mod := new(big.Int)
	var out []byte
	for n.Cmp(zero) > 0 {
		n.DivMod(n, base, mod)
		out = append(out, base62Alphabet[mod.Int64()])
	}
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}
	return string(out)
}
