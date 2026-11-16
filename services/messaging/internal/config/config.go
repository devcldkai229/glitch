package config

import (
	"fmt"
	"os"
	"strings"
	"time"
)

// Config holds process configuration for the Messaging API.
type Config struct {
	Port        string
	DatabaseURL string

	Issuer       string
	ClientID     string
	JWKSURL      string
	JWKSCacheTTL time.Duration

	IdentityBaseURL     string
	IdentityInternalKey string

	CommunityBaseURL     string
	CommunityInternalKey string

	// RedisURL is optional; empty disables Redis-backed limits and relay pub (fail-open).
	RedisURL string
}

// Load reads configuration from the environment.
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
		Port:                 port,
		DatabaseURL:          strings.TrimSpace(os.Getenv("DATABASE_URL")),
		Issuer:               strings.TrimSpace(os.Getenv("COGNITO_ISSUER")),
		ClientID:             strings.TrimSpace(os.Getenv("COGNITO_CLIENT_ID")),
		JWKSURL:              strings.TrimSpace(os.Getenv("JWKS_URL")),
		JWKSCacheTTL:         ttl,
		IdentityBaseURL:      strings.TrimSpace(os.Getenv("IDENTITY_INTERNAL_URL")),
		IdentityInternalKey:  strings.TrimSpace(os.Getenv("IDENTITY_INTERNAL_API_KEY")),
		CommunityBaseURL:     strings.TrimSpace(os.Getenv("COMMUNITY_INTERNAL_URL")),
		CommunityInternalKey: strings.TrimSpace(os.Getenv("COMMUNITY_INTERNAL_API_KEY")),
		RedisURL:             strings.TrimSpace(os.Getenv("REDIS_URL")),
	}
	if cfg.DatabaseURL == "" {
		return Config{}, fmt.Errorf("DATABASE_URL is required")
	}
	if cfg.Issuer == "" || cfg.ClientID == "" || cfg.JWKSURL == "" {
		return Config{}, fmt.Errorf("COGNITO_ISSUER, COGNITO_CLIENT_ID, and JWKS_URL are required")
	}
	if cfg.IdentityBaseURL == "" {
		cfg.IdentityBaseURL = "http://127.0.0.1:8081"
	}
	if cfg.CommunityBaseURL == "" {
		cfg.CommunityBaseURL = "http://127.0.0.1:8082"
	}
	return cfg, nil
}

// DefaultPort is the local development listen port.
const DefaultPort = "8083"
