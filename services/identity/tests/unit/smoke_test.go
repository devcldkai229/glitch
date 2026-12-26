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

func setMinimalAuthEnv(t *testing.T) {
	t.Helper()
	t.Setenv("DATABASE_URL", "postgres://identity_app:x@127.0.0.1:5433/glitch?sslmode=disable")
	t.Setenv("AUTH_ISSUER", "https://auth.glitch.local")
	t.Setenv("AUTH_CLIENT_ID", "glitch-web")
	t.Setenv("AUTH_SIGNING_KEY_FILE", "testdata/signer")
	t.Setenv("AUTH_PUBLIC_JWKS_URL", "")
}

func TestLoadUsesDefaultWhenPortUnset(t *testing.T) {
	setMinimalAuthEnv(t)
	t.Setenv("PORT", "")
	cfg, err := config.Load(config.DefaultPort)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Port != config.DefaultPort {
		t.Fatalf("Port = %q, want %q", cfg.Port, config.DefaultPort)
	}
	if cfg.Issuer != "https://auth.glitch.local" || cfg.PublicJWKSURL != "http://localhost:8081/.well-known/jwks.json" {
		t.Fatalf("Issuer = %q JWKS = %q", cfg.Issuer, cfg.PublicJWKSURL)
	}
}

func TestLoadUsesEnvPort(t *testing.T) {
	setMinimalAuthEnv(t)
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
	setMinimalAuthEnv(t)
	t.Setenv("DATABASE_URL", "")
	if _, err := config.Load(config.DefaultPort); err == nil {
		t.Fatal("expected error for missing DATABASE_URL")
	}
}
