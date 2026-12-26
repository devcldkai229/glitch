package staff

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base32"
	"encoding/base64"
	"strings"
)

// NewOpaque returns a random 32-byte handle, base64url without padding. Used
// for session handles and tickets; only HashOpaque of it is stored.
func NewOpaque() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// HashOpaque is the stored form of a handle or ticket. purpose separates the
// kinds, so a ticket hash never matches a session handle.
func HashOpaque(purpose, raw string) []byte {
	sum := sha256.Sum256([]byte("glitch-ops-" + purpose + "\x00" + strings.TrimSpace(raw)))
	return sum[:]
}

var recoveryAlphabet = base32.StdEncoding.WithPadding(base32.NoPadding)

// NewRecoveryCodes returns n codes shaped XXXXX-XXXXX (50 bits each).
func NewRecoveryCodes(n int) ([]string, error) {
	out := make([]string, n)
	for i := range out {
		b := make([]byte, 7)
		if _, err := rand.Read(b); err != nil {
			return nil, err
		}
		s := recoveryAlphabet.EncodeToString(b)[:10]
		out[i] = s[:5] + "-" + s[5:]
	}
	return out, nil
}

// NormalizeRecoveryCode upper-cases and drops separators and spaces.
func NormalizeRecoveryCode(code string) string {
	code = strings.ToUpper(strings.TrimSpace(code))
	return strings.NewReplacer("-", "", " ", "").Replace(code)
}

// RecoveryCodeMessage is what is MACed (ports.SecretSealer.MAC) to store a
// recovery code: bound to its staff member, so one guess never tests the
// codes of everyone.
func RecoveryCodeMessage(staffID, code string) []byte {
	return []byte("glitch-ops-recovery\x00" + staffID + "\x00" + NormalizeRecoveryCode(code))
}

// FactorAAD binds a sealed TOTP secret to its factor row.
func FactorAAD(factorID string) []byte { return []byte("glitch-ops-totp\x00" + factorID) }

// NormalizeEmail is the unique key of staff_accounts.
func NormalizeEmail(email string) string { return strings.ToLower(strings.TrimSpace(email)) }

// MaskEmail keeps the first character of the local part and the domain.
func MaskEmail(email string) string {
	at := strings.LastIndexByte(email, '@')
	if at < 1 {
		return "***"
	}
	return email[:1] + "***" + email[at:]
}
