package config

import (
	"os"
	"strings"
	"time"
)

// Mode selects how tokens are verified.
type Mode string

const (
	ModeFixture Mode = "fixture"
	ModeJWKS    Mode = "jwks"
)

// Config holds process configuration.
type Config struct {
	Port           string
	Mode           Mode
	Issuer         string
	ClientID       string
	JWKSURL        string
	JWKSCacheTTL   time.Duration
	FixtureIssuer  string
	FixtureClient  string
}

// Load reads configuration from the environment.
func Load(defaultPort string) Config {
	port := os.Getenv("PORT")
	if port == "" {
		port = defaultPort
	}
	mode := Mode(strings.ToLower(strings.TrimSpace(os.Getenv("AUTH_MODE"))))
	if mode == "" {
		mode = ModeFixture
	}

	issuer := os.Getenv("COGNITO_ISSUER")
	clientID := os.Getenv("COGNITO_CLIENT_ID")
	jwksURL := os.Getenv("JWKS_URL")

	fixtureIssuer := os.Getenv("FIXTURE_ISSUER")
	if fixtureIssuer == "" {
		fixtureIssuer = "https://fixture.glitch.local/local"
	}
	fixtureClient := os.Getenv("FIXTURE_CLIENT_ID")
	if fixtureClient == "" {
		fixtureClient = "glitch-local-client"
	}

	if mode == ModeFixture {
		issuer = fixtureIssuer
		clientID = fixtureClient
	}

	ttl := 5 * time.Minute
	if v := os.Getenv("JWKS_CACHE_TTL"); v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			ttl = d
		}
	}

	return Config{
		Port:          port,
		Mode:          mode,
		Issuer:        issuer,
		ClientID:      clientID,
		JWKSURL:       jwksURL,
		JWKSCacheTTL:  ttl,
		FixtureIssuer: fixtureIssuer,
		FixtureClient: fixtureClient,
	}
}

// DefaultPort is the listen port inside the Compose network.
const DefaultPort = "8080"
