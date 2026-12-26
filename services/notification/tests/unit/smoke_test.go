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
	t.Setenv("JWKS_URL", "") // Nx loads the local env file; the worker path must not see a JWKS URL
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

// EXPO_PUSH_URL may only point at Expo: device tokens and the access token
// must not go to another host.
func TestLoadExpoPushURL(t *testing.T) {
	t.Setenv("PORT", "19099")
	t.Setenv("DATABASE_URL", "postgres://x")
	t.Setenv("AUTH_ISSUER", "")
	t.Setenv("JWKS_URL", "")
	t.Setenv("COMMUNITY_INTERNAL_API_KEY", "")
	for _, bad := range []string{"http://exp.host/--/api/v2/push", "https://evil.example/--/api/v2/push",
		"https://exp.host.evil.example/", "https://user@exp.host/"} {
		t.Setenv("EXPO_PUSH_URL", bad)
		if _, err := config.Load(config.DefaultPort, false); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
	t.Setenv("EXPO_PUSH_URL", "https://exp.host/--/api/v2/push")
	if _, err := config.Load(config.DefaultPort, false); err != nil {
		t.Fatalf("refused the Expo URL: %v", err)
	}
}
