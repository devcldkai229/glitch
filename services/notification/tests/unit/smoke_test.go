package unit_test

import (
	"testing"

	"github.com/devcldkai229/glitch/services/notification/internal/bootstrap"
)

func TestDefaultPort(t *testing.T) {
	t.Parallel()
	if got := bootstrap.DefaultPort; got != "8085" {
		t.Fatalf("DefaultPort = %q, want %q", got, "8085")
	}
}

func TestLoadUsesDefaultWhenPortUnset(t *testing.T) {
	t.Setenv("PORT", "")
	cfg := bootstrap.Load(bootstrap.DefaultPort)
	if cfg.Port != bootstrap.DefaultPort {
		t.Fatalf("Port = %q, want %q", cfg.Port, bootstrap.DefaultPort)
	}
}

func TestLoadUsesEnvPort(t *testing.T) {
	t.Setenv("PORT", "19099")
	cfg := bootstrap.Load(bootstrap.DefaultPort)
	if cfg.Port != "19099" {
		t.Fatalf("Port = %q, want 19099", cfg.Port)
	}
}
