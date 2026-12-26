package unit_test

import (
	"testing"

	"github.com/devcldkai229/glitch/services/identity/internal/config"
)

func TestLoadRejectsBadAuthSettings(t *testing.T) {
	cases := map[string][2]string{
		"http issuer":       {"AUTH_ISSUER", "http://auth.glitch.local"},
		"empty client":      {"AUTH_CLIENT_ID", ""},
		"no signing key":    {"AUTH_SIGNING_KEY_FILE", ""},
		"remote http jwks":  {"AUTH_PUBLIC_JWKS_URL", "http://evil.example/jwks.json"},
		"access ttl 1 day":  {"AUTH_ACCESS_TTL", "24h"},
		"refresh ttl 1 sec": {"AUTH_REFRESH_TTL", "1s"},
	}
	for name, kv := range cases {
		t.Run(name, func(t *testing.T) {
			setMinimalAuthEnv(t)
			t.Setenv(kv[0], kv[1])
			if _, err := config.Load(config.DefaultPort); err == nil {
				t.Fatalf("expected %s=%q to be rejected", kv[0], kv[1])
			}
		})
	}
}
