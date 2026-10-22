package config

import (
	"fmt"
	"os"
	"strings"
	"time"
)

// Config holds process configuration for the Identity API.
type Config struct {
	Port         string
	DatabaseURL  string
	Issuer       string
	ClientID     string
	JWKSURL      string
	JWKSCacheTTL time.Duration
	Region       string
	UserPoolID   string
}

// Load reads configuration from the environment. Cognito JWKS settings are required.
func Load(defaultPort string) (Config, error) {
	port := os.Getenv("PORT")
	if port == "" {
		port = defaultPort
	}

	ttl := 5 * time.Minute
	if v := os.Getenv("JWKS_CACHE_TTL"); v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			ttl = d
		}
	}

	cfg := Config{
		Port:         port,
		DatabaseURL:  strings.TrimSpace(os.Getenv("DATABASE_URL")),
		Region:       strings.TrimSpace(os.Getenv("COGNITO_REGION")),
		UserPoolID:   strings.TrimSpace(os.Getenv("COGNITO_USER_POOL_ID")),
		ClientID:     strings.TrimSpace(os.Getenv("COGNITO_CLIENT_ID")),
		Issuer:       strings.TrimSpace(os.Getenv("COGNITO_ISSUER")),
		JWKSURL:      strings.TrimSpace(os.Getenv("JWKS_URL")),
		JWKSCacheTTL: ttl,
	}

	if cfg.DatabaseURL == "" {
		return Config{}, fmt.Errorf("DATABASE_URL is required")
	}
	if err := cfg.resolveJWKS(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

func (c *Config) resolveJWKS() error {
	if c.ClientID == "" {
		return fmt.Errorf("COGNITO_CLIENT_ID is required")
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
		return fmt.Errorf("requires COGNITO_REGION+COGNITO_USER_POOL_ID or COGNITO_ISSUER+JWKS_URL")
	}

	if !strings.HasPrefix(c.Issuer, "https://cognito-idp.") || !strings.Contains(c.Issuer, ".amazonaws.com/") {
		return fmt.Errorf("COGNITO_ISSUER must be https://cognito-idp.<region>.amazonaws.com/<poolId>")
	}
	if !strings.HasPrefix(c.JWKSURL, "https://cognito-idp.") || !strings.HasSuffix(c.JWKSURL, "/.well-known/jwks.json") {
		return fmt.Errorf("JWKS_URL must be https://cognito-idp.<region>.amazonaws.com/<poolId>/.well-known/jwks.json")
	}
	if !strings.HasPrefix(c.JWKSURL, c.Issuer) {
		return fmt.Errorf("JWKS_URL must match COGNITO_ISSUER")
	}
	if derivedIssuer != "" && c.Issuer != derivedIssuer {
		return fmt.Errorf("COGNITO_ISSUER does not match COGNITO_REGION/COGNITO_USER_POOL_ID")
	}
	if derivedJWKS != "" && c.JWKSURL != derivedJWKS {
		return fmt.Errorf("JWKS_URL does not match COGNITO_REGION/COGNITO_USER_POOL_ID")
	}
	return nil
}

// DefaultPort is the local development listen port for this service.
const DefaultPort = "8081"
