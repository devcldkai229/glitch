package confirmreset

import (
	"crypto/rand"
	"fmt"
	"math/big"

	"github.com/devcldkai229/glitch/services/identity/internal/application/register"
)

const (
	tempPasswordLen = 16
	pwLower         = "abcdefghijklmnopqrstuvwxyz"
	pwUpper         = "ABCDEFGHIJKLMNOPQRSTUVWXYZ"
	pwDigit         = "0123456789"
	pwAll           = pwLower + pwUpper + pwDigit
)

// generateTempPassword returns a password that always satisfies the GLITCH login
// policy (min 12, upper+lower+digit, no symbol required) so USER_PASSWORD_AUTH login works.
func generateTempPassword() (string, error) {
	for attempt := 0; attempt < 8; attempt++ {
		pw, err := generateTempPasswordOnce()
		if err != nil {
			return "", err
		}
		if register.ValidatePassword(pw) {
			return pw, nil
		}
	}
	return "", fmt.Errorf("confirmreset: failed to generate policy-compliant password")
}

func generateTempPasswordOnce() (string, error) {
	buf := make([]byte, tempPasswordLen)
	// Guarantee class coverage in the first three slots, then fill.
	classes := []string{pwLower, pwUpper, pwDigit}
	for i, set := range classes {
		n, err := rand.Int(rand.Reader, big.NewInt(int64(len(set))))
		if err != nil {
			return "", fmt.Errorf("confirmreset: rand: %w", err)
		}
		buf[i] = set[n.Int64()]
	}
	for i := len(classes); i < tempPasswordLen; i++ {
		n, err := rand.Int(rand.Reader, big.NewInt(int64(len(pwAll))))
		if err != nil {
			return "", fmt.Errorf("confirmreset: rand: %w", err)
		}
		buf[i] = pwAll[n.Int64()]
	}
	// Shuffle so required chars are not always prefix.
	for i := len(buf) - 1; i > 0; i-- {
		jBig, err := rand.Int(rand.Reader, big.NewInt(int64(i+1)))
		if err != nil {
			return "", fmt.Errorf("confirmreset: shuffle: %w", err)
		}
		j := int(jBig.Int64())
		buf[i], buf[j] = buf[j], buf[i]
	}
	return string(buf), nil
}
