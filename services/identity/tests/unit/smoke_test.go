package unit_test

import (
	"testing"

	"github.com/devcldkai229/glitch/services/identity/internal/config"
)

func TestDefaultPort(t *testing.T) {
	t.Parallel()
	if got := config.DefaultPort; got != "8081" {
		t.Fatalf("DefaultPort = %q, want %q", got, "8081")
	}
}

func setMinimalCognitoEnv(t *testing.T) {
	t.Helper()
	t.Setenv("DATABASE_URL", "postgres://identity_app:x@127.0.0.1:5433/glitch?sslmode=disable")
	t.Setenv("COGNITO_REGION", "ap-southeast-1")
	t.Setenv("COGNITO_USER_POOL_ID", "ap-southeast-1_Example")
	t.Setenv("COGNITO_CLIENT_ID", "client123")
	t.Setenv("COGNITO_ISSUER", "")
	t.Setenv("JWKS_URL", "")
}

func TestLoadUsesDefaultWhenPortUnset(t *testing.T) {
	setMinimalCognitoEnv(t)
	t.Setenv("PORT", "")
	cfg, err := config.Load(config.DefaultPort)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Port != config.DefaultPort {
		t.Fatalf("Port = %q, want %q", cfg.Port, config.DefaultPort)
	}
	wantIssuer := "https://cognito-idp.ap-southeast-1.amazonaws.com/ap-southeast-1_Example"
	if cfg.Issuer != wantIssuer {
		t.Fatalf("Issuer = %q", cfg.Issuer)
	}
}

func TestLoadUsesEnvPort(t *testing.T) {
	setMinimalCognitoEnv(t)
	t.Setenv("PORT", "19099")
	cfg, err := config.Load(config.DefaultPort)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Port != "19099" {
		t.Fatalf("Port = %q, want 19099", cfg.Port)
	}
}

func TestLoadRequiresDatabaseURL(t *testing.T) {
	t.Setenv("DATABASE_URL", "")
	t.Setenv("COGNITO_CLIENT_ID", "client123")
	t.Setenv("COGNITO_REGION", "ap-southeast-1")
	t.Setenv("COGNITO_USER_POOL_ID", "ap-southeast-1_Example")
	if _, err := config.Load(config.DefaultPort); err == nil {
		t.Fatal("expected error for missing DATABASE_URL")
	}
}
