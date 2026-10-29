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

func TestLoadUsesDefaultWhenPortUnset(t *testing.T) {
	t.Setenv("PORT", "")
	cfg := config.Load(config.DefaultPort)
	if cfg.Port != config.DefaultPort {
		t.Fatalf("Port = %q, want %q", cfg.Port, config.DefaultPort)
	}
}

func TestLoadUsesEnvPort(t *testing.T) {
	t.Setenv("PORT", "19099")
	cfg := config.Load(config.DefaultPort)
	if cfg.Port != "19099" {
		t.Fatalf("Port = %q, want 19099", cfg.Port)
	}
}
