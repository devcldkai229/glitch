package config

import (
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/devcldkai229/glitch/libs/go/platform/authcfg"
)

// Mode selects how tokens are verified. Only JWKS exists: tokens come from
// Identity (GL-ADR-065). The old "fixture" mode minted tokens without a login
// and was removed; AUTH_MODE=fixture now fails at startup.
type Mode string

const ModeJWKS Mode = "jwks"

// Config holds process configuration.
type Config struct {
	Port         string
	Mode         Mode
	Issuer       string
	ClientID     string
	JWKSURL      string
	JWKSCacheTTL time.Duration
}

// Load reads configuration from the environment.
func Load(defaultPort string) (Config, error) {
	port := os.Getenv("PORT")
	if port == "" {
		port = defaultPort
	}
	mode := Mode(strings.ToLower(strings.TrimSpace(os.Getenv("AUTH_MODE"))))
	if mode == "" {
		mode = ModeJWKS
	}
	if mode != ModeJWKS {
		return Config{}, fmt.Errorf("unsupported AUTH_MODE=%q (only jwks; fixture tokens were removed)", mode)
	}

	ttl := 5 * time.Minute
	if v := os.Getenv("JWKS_CACHE_TTL"); v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			ttl = d
		}
	}

	cfg := Config{
		Port:         port,
		Mode:         mode,
		JWKSCacheTTL: ttl,
		ClientID:     strings.TrimSpace(os.Getenv("AUTH_CLIENT_ID")),
		Issuer:       strings.TrimSpace(os.Getenv("AUTH_ISSUER")),
		JWKSURL:      strings.TrimSpace(os.Getenv("JWKS_URL")),
	}

	if err := cfg.resolveJWKS(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

// resolveJWKS validates the Identity-issued token settings (GL-ADR-065):
// https issuer identifier, client id, JWKS over https or a local http host.
func (c *Config) resolveJWKS() error {
	if c.Issuer == "" || c.ClientID == "" || c.JWKSURL == "" {
		return fmt.Errorf("jwks mode requires AUTH_ISSUER, AUTH_CLIENT_ID and JWKS_URL")
	}
	return authcfg.Settings{Issuer: c.Issuer, ClientID: c.ClientID, JWKSURL: c.JWKSURL}.Validate()
}

// DefaultPort is the listen port inside the Compose network.
const DefaultPort = "8080"
