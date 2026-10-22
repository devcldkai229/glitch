package unit_test

import (
	"testing"

	"github.com/devcldkai229/glitch/services/identity/internal/config"
)

func TestLoadRejectsNonCognitoIssuer(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://identity_app:x@127.0.0.1:5433/glitch")
	t.Setenv("COGNITO_CLIENT_ID", "client123")
	t.Setenv("COGNITO_ISSUER", "https://evil.example/pool")
	t.Setenv("JWKS_URL", "https://evil.example/pool/.well-known/jwks.json")
	t.Setenv("COGNITO_REGION", "")
	t.Setenv("COGNITO_USER_POOL_ID", "")
	if _, err := config.Load(config.DefaultPort); err == nil {
		t.Fatal("expected non-cognito issuer rejection")
	}
}
