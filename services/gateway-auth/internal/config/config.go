package config

import (
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/devcldkai229/glitch/libs/go/platform/authcfg"
)

// Mode selects how tokens are verified.
type Mode string

const (
	ModeFixture Mode = "fixture"
	ModeJWKS    Mode = "jwks"
)

// Config holds process configuration.
type Config struct {
	Port          string
	Mode          Mode
	Issuer        string
	ClientID      string
	JWKSURL       string
	JWKSCacheTTL  time.Duration
	FixtureIssuer string
	FixtureClient string
}

// Load reads configuration from the environment.
func Load(defaultPort string) (Config, error) {
	port := os.Getenv("PORT")
	if port == "" {
		port = defaultPort
	}
	mode := Mode(strings.ToLower(strings.TrimSpace(os.Getenv("AUTH_MODE"))))
	if mode == "" {
		mode = ModeFixture
	}

	fixtureIssuer := os.Getenv("FIXTURE_ISSUER")
	if fixtureIssuer == "" {
		fixtureIssuer = "https://fixture.glitch.local/local"
	}
	fixtureClient := os.Getenv("FIXTURE_CLIENT_ID")
	if fixtureClient == "" {
		fixtureClient = "glitch-local-client"
	}

	ttl := 5 * time.Minute
	if v := os.Getenv("JWKS_CACHE_TTL"); v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			ttl = d
		}
	}

	cfg := Config{
		Port:          port,
		Mode:          mode,
		JWKSCacheTTL:  ttl,
		FixtureIssuer: fixtureIssuer,
		FixtureClient: fixtureClient,
		ClientID:      strings.TrimSpace(os.Getenv("AUTH_CLIENT_ID")),
		Issuer:        strings.TrimSpace(os.Getenv("AUTH_ISSUER")),
		JWKSURL:       strings.TrimSpace(os.Getenv("JWKS_URL")),
	}

	switch mode {
	case ModeFixture:
		cfg.Issuer = fixtureIssuer
		cfg.ClientID = fixtureClient
		return cfg, nil
	case ModeJWKS:
		if err := cfg.resolveJWKS(); err != nil {
			return Config{}, err
		}
		return cfg, nil
	default:
		return Config{}, fmt.Errorf("unsupported AUTH_MODE=%q (use fixture|jwks)", mode)
	}
}

// resolveJWKS validates the Identity-issued token settings (GL-ADR-071):
// https issuer identifier, client id, JWKS over https or a local http host.
func (c *Config) resolveJWKS() error {
	if c.Issuer == "" || c.ClientID == "" || c.JWKSURL == "" {
		return fmt.Errorf("jwks mode requires AUTH_ISSUER, AUTH_CLIENT_ID and JWKS_URL")
	}
	return authcfg.Settings{Issuer: c.Issuer, ClientID: c.ClientID, JWKSURL: c.JWKSURL}.Validate()
}

// DefaultPort is the listen port inside the Compose network.
const DefaultPort = "8080"
