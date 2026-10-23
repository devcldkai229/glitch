package confirmreset

import (
	"testing"

	"github.com/devcldkai229/glitch/services/identity/internal/application/register"
)

func TestGenerateTempPassword_MatchesCognitoLoginPolicy(t *testing.T) {
	t.Parallel()
	for i := 0; i < 64; i++ {
		pw, err := generateTempPassword()
		if err != nil {
			t.Fatalf("attempt %d: %v", i, err)
		}
		if !register.ValidatePassword(pw) {
			t.Fatalf("attempt %d: password fails login/Cognito policy", i)
		}
		if len(pw) < 12 {
			t.Fatalf("attempt %d: too short", i)
		}
	}
}
