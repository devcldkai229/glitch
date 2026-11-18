package unit_test

import (
	"testing"

	"github.com/devcldkai229/glitch/services/subscription/internal/config"
)

func TestDefaultPort(t *testing.T) {
	t.Parallel()
	if got := config.DefaultPort; got != "8086" {
		t.Fatalf("DefaultPort = %q, want %q", got, "8086")
	}
}

func setRequiredEnv(t *testing.T) {
	t.Helper()
	t.Setenv("DATABASE_URL", "postgres://x")
	t.Setenv("COGNITO_ISSUER", "https://cognito-idp.x.amazonaws.com/p")
	t.Setenv("COGNITO_CLIENT_ID", "c")
	t.Setenv("JWKS_URL", "https://x/jwks")
}

func TestLoadUsesDefaultWhenPortUnset(t *testing.T) {
	setRequiredEnv(t)
	t.Setenv("PORT", "")
	cfg, err := config.Load(config.DefaultPort)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Port != config.DefaultPort {
		t.Fatalf("Port = %q, want %q", cfg.Port, config.DefaultPort)
	}
}

func TestLoadUsesEnvPort(t *testing.T) {
	setRequiredEnv(t)
	t.Setenv("PORT", "19099")
	cfg, err := config.Load(config.DefaultPort)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Port != "19099" {
		t.Fatalf("Port = %q, want 19099", cfg.Port)
	}
}
