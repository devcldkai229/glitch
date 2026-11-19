package unit_test

import (
	"testing"

	"github.com/devcldkai229/glitch/services/realtime/internal/config"
)

func setRequiredEnv(t *testing.T) {
	t.Setenv("COGNITO_ISSUER", "https://issuer.test")
	t.Setenv("COGNITO_CLIENT_ID", "client")
	t.Setenv("JWKS_URL", "https://issuer.test/.well-known/jwks.json")
	t.Setenv("REDIS_URL", "redis://127.0.0.1:6379")
}

func TestDefaultPort(t *testing.T) {
	t.Parallel()
	if got := config.DefaultPort; got != "8084" {
		t.Fatalf("DefaultPort = %q, want %q", got, "8084")
	}
}

func TestLoadUsesDefaultsWhenUnset(t *testing.T) {
	setRequiredEnv(t)
	t.Setenv("PORT", "")
	cfg, err := config.Load(config.DefaultPort)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Port != config.DefaultPort || cfg.SendQueue != 256 || cfg.MaxSubs != 100 || cfg.MaxFrame != 16<<10 {
		t.Fatalf("defaults: %+v", cfg)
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

func TestLoadFailsFastWithoutRedisOrCognito(t *testing.T) {
	setRequiredEnv(t)
	t.Setenv("REDIS_URL", "")
	if _, err := config.Load(config.DefaultPort); err == nil {
		t.Fatal("expected error without REDIS_URL")
	}
	setRequiredEnv(t)
	t.Setenv("JWKS_URL", "")
	if _, err := config.Load(config.DefaultPort); err == nil {
		t.Fatal("expected error without JWKS_URL")
	}
}
