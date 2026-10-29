package config

import (
	"fmt"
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
	Port          string
	Mode          Mode
	Issuer        string
	ClientID      string
	JWKSURL       string
	JWKSCacheTTL  time.Duration
	FixtureIssuer string
	FixtureClient string
	Region        string
	UserPoolID    string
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
		Region:        strings.TrimSpace(os.Getenv("COGNITO_REGION")),
		UserPoolID:    strings.TrimSpace(os.Getenv("COGNITO_USER_POOL_ID")),
		ClientID:      strings.TrimSpace(os.Getenv("COGNITO_CLIENT_ID")),
		Issuer:        strings.TrimSpace(os.Getenv("COGNITO_ISSUER")),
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

func (c *Config) resolveJWKS() error {
	if c.ClientID == "" {
		return fmt.Errorf("jwks mode requires COGNITO_CLIENT_ID")
	}

	derivedIssuer := ""
	derivedJWKS := ""
	if c.Region != "" && c.UserPoolID != "" {
		derivedIssuer = fmt.Sprintf("https://cognito-idp.%s.amazonaws.com/%s", c.Region, c.UserPoolID)
		derivedJWKS = derivedIssuer + "/.well-known/jwks.json"
	}

	if c.Issuer == "" {
		c.Issuer = derivedIssuer
	}
	if c.JWKSURL == "" {
		c.JWKSURL = derivedJWKS
	}
	if c.Issuer == "" || c.JWKSURL == "" {
		return fmt.Errorf("jwks mode requires COGNITO_REGION+COGNITO_USER_POOL_ID or COGNITO_ISSUER+JWKS_URL")
	}

	if !strings.HasPrefix(c.Issuer, "https://cognito-idp.") || !strings.Contains(c.Issuer, ".amazonaws.com/") {
		return fmt.Errorf("COGNITO_ISSUER must be https://cognito-idp.<region>.amazonaws.com/<poolId>")
	}
	if !strings.HasPrefix(c.JWKSURL, c.Issuer+"/") && c.JWKSURL != c.Issuer+"/.well-known/jwks.json" {
		// require JWKS under the same issuer host path
		if !strings.HasPrefix(c.JWKSURL, "https://cognito-idp.") || !strings.HasSuffix(c.JWKSURL, "/.well-known/jwks.json") {
			return fmt.Errorf("JWKS_URL must be https://cognito-idp.<region>.amazonaws.com/<poolId>/.well-known/jwks.json")
		}
		if !strings.HasPrefix(c.JWKSURL, c.Issuer) {
			return fmt.Errorf("JWKS_URL must match COGNITO_ISSUER")
		}
	}
	if derivedIssuer != "" && c.Issuer != derivedIssuer {
		return fmt.Errorf("COGNITO_ISSUER does not match COGNITO_REGION/COGNITO_USER_POOL_ID")
	}
	if derivedJWKS != "" && c.JWKSURL != derivedJWKS {
		return fmt.Errorf("JWKS_URL does not match COGNITO_REGION/COGNITO_USER_POOL_ID")
	}
	return nil
}

// DefaultPort is the listen port inside the Compose network.
const DefaultPort = "8080"
