package unit_test

import (
	"strings"
	"testing"

	"github.com/devcldkai229/glitch/services/notification/internal/config"
)

func TestDefaultPort(t *testing.T) {
	t.Parallel()
	if got := config.DefaultPort; got != "8085" {
		t.Fatalf("DefaultPort = %q, want %q", got, "8085")
	}
}

func TestLoadPortAndRequiredEnv(t *testing.T) {
	t.Setenv("PORT", "19099")
	t.Setenv("DATABASE_URL", "postgres://x")
	t.Setenv("AUTH_ISSUER", "")
	if _, err := config.Load(config.DefaultPort, true); err == nil {
		t.Fatal("API config must require token verification")
	}
	cfg, err := config.Load(config.DefaultPort, false)
	if err != nil || cfg.Port != "19099" {
		t.Fatalf("worker config: %+v %v", cfg, err)
	}
	t.Setenv("COMMUNITY_INTERNAL_API_KEY", "<generate-locally>")
	if _, err := config.Load(config.DefaultPort, false); err == nil {
		t.Fatal("placeholder internal key must be refused")
	}
	t.Setenv("COMMUNITY_INTERNAL_API_KEY", strings.Repeat("k", 31))
	if _, err := config.Load(config.DefaultPort, false); err == nil {
		t.Fatal("short internal key must be refused")
	}
}
