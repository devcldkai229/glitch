// Package totp implements RFC 6238 time-based one-time passwords
// (HMAC-SHA1, 30-second steps, 6 digits) with the standard library only.
package totp

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1" //nolint:gosec // RFC 6238 default; HMAC-SHA1 is not broken as a MAC
	"crypto/subtle"
	"encoding/base32"
	"encoding/binary"
	"fmt"
	"net/url"
	"time"
)

// Parameters of every GLITCH ops factor; authenticator apps assume them.
const (
	Step     = 30 * time.Second
	Digits   = 6
	Skew     = 1 // accepted drift, in steps, on each side
	SecretSz = 20
)

var b32 = base32.StdEncoding.WithPadding(base32.NoPadding)

// NewSecret returns SecretSz random bytes.
func NewSecret() ([]byte, error) {
	s := make([]byte, SecretSz)
	if _, err := rand.Read(s); err != nil {
		return nil, fmt.Errorf("totp: secret: %w", err)
	}
	return s, nil
}

// StepAt is the time step counter of t.
func StepAt(t time.Time) int64 { return t.Unix() / int64(Step/time.Second) }

// Code is the code of secret at counter step.
func Code(secret []byte, step int64) string {
	var msg [8]byte
	binary.BigEndian.PutUint64(msg[:], uint64(step))
	mac := hmac.New(sha1.New, secret)
	mac.Write(msg[:])
	sum := mac.Sum(nil)
	off := sum[len(sum)-1] & 0x0f
	bin := binary.BigEndian.Uint32(sum[off:off+4]) & 0x7fffffff
	return fmt.Sprintf("%06d", bin%1_000_000)
}

// Verify checks code against the steps around now and returns the matching
// step. Steps at or below lastStep are refused, so a code (or an older one)
// is never accepted twice. Every candidate is compared, in constant time.
func Verify(secret []byte, code string, now time.Time, lastStep *int64) (int64, bool) {
	if len(code) != Digits {
		return 0, false
	}
	for i := 0; i < Digits; i++ {
		if code[i] < '0' || code[i] > '9' {
			return 0, false
		}
	}
	cur := StepAt(now)
	var match int64
	ok := 0
	for s := cur - Skew; s <= cur+Skew; s++ {
		eq := subtle.ConstantTimeCompare([]byte(Code(secret, s)), []byte(code))
		if eq == 1 && ok == 0 && (lastStep == nil || s > *lastStep) {
			match, ok = s, 1
		}
	}
	return match, ok == 1
}

// URI is the otpauth:// URI authenticator apps scan.
func URI(issuer, account string, secret []byte) string {
	v := url.Values{}
	v.Set("secret", b32.EncodeToString(secret))
	v.Set("issuer", issuer)
	v.Set("algorithm", "SHA1")
	v.Set("digits", fmt.Sprint(Digits))
	v.Set("period", fmt.Sprint(int(Step/time.Second)))
	return "otpauth://totp/" + url.PathEscape(issuer+":"+account) + "?" + v.Encode()
}
