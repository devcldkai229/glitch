package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/devcldkai229/glitch/libs/go/platform/authcfg"
	"github.com/devcldkai229/glitch/libs/go/platform/s3conn"
)

// Config holds process configuration for the Community API.
type Config struct {
	Port        string
	DatabaseURL string

	Issuer       string
	ClientID     string
	JWKSURL      string
	JWKSCacheTTL time.Duration

	IdentityBaseURL     string
	IdentityInternalKey string

	// InternalAPIKey authenticates service-to-service calls into Community (#57/#59).
	InternalAPIKey string

	// Subscription #13 (plan limits). Empty URL = hard caps only (logged).
	SubscriptionInternalURL string
	SubscriptionInternalKey string

	S3Mode            string // S3_MODE: localstack (default) or aws
	S3Profile         string // S3_AWS_PROFILE (aws mode)
	S3Endpoint        string
	S3PresignEndpoint string
	S3Bucket          string
	S3Region          string
	S3AccessKeyID     string
	S3SecretAccessKey string
	S3PresignTTL      time.Duration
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
	s3TTL := 5 * time.Minute
	if v := os.Getenv("S3_PRESIGN_TTL"); v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			s3TTL = d
		} else if secs, err := strconv.Atoi(v); err == nil {
			s3TTL = time.Duration(secs) * time.Second
		}
	}
	cfg := Config{
		Port:                    port,
		DatabaseURL:             strings.TrimSpace(os.Getenv("DATABASE_URL")),
		Issuer:                  strings.TrimSpace(os.Getenv("AUTH_ISSUER")),
		ClientID:                strings.TrimSpace(os.Getenv("AUTH_CLIENT_ID")),
		JWKSURL:                 strings.TrimSpace(os.Getenv("JWKS_URL")),
		JWKSCacheTTL:            ttl,
		IdentityBaseURL:         strings.TrimSpace(os.Getenv("IDENTITY_INTERNAL_URL")),
		IdentityInternalKey:     strings.TrimSpace(os.Getenv("IDENTITY_INTERNAL_API_KEY")),
		SubscriptionInternalURL: strings.TrimRight(strings.TrimSpace(os.Getenv("SUBSCRIPTION_INTERNAL_URL")), "/"),
		SubscriptionInternalKey: strings.TrimSpace(os.Getenv("SUBSCRIPTION_INTERNAL_API_KEY")),
		InternalAPIKey:          strings.TrimSpace(os.Getenv("COMMUNITY_INTERNAL_API_KEY")),
		S3Mode:                  strings.TrimSpace(os.Getenv("S3_MODE")),
		S3Profile:               strings.TrimSpace(os.Getenv("S3_AWS_PROFILE")),
		S3Endpoint:              strings.TrimSpace(os.Getenv("S3_ENDPOINT")),
		S3PresignEndpoint:       strings.TrimSpace(os.Getenv("S3_PRESIGN_ENDPOINT")),
		S3Bucket:                strings.TrimSpace(os.Getenv("S3_BUCKET")),
		S3Region:                strings.TrimSpace(os.Getenv("S3_REGION")),
		S3AccessKeyID:           strings.TrimSpace(os.Getenv("S3_ACCESS_KEY_ID")),
		S3SecretAccessKey:       strings.TrimSpace(os.Getenv("S3_SECRET_ACCESS_KEY")),
		S3PresignTTL:            s3TTL,
	}
	if cfg.DatabaseURL == "" {
		return Config{}, fmt.Errorf("DATABASE_URL is required")
	}
	if cfg.Issuer == "" || cfg.ClientID == "" || cfg.JWKSURL == "" {
		return Config{}, fmt.Errorf("AUTH_ISSUER, AUTH_CLIENT_ID, and JWKS_URL are required")
	}
	if err := (authcfg.Settings{Issuer: cfg.Issuer, ClientID: cfg.ClientID, JWKSURL: cfg.JWKSURL}).Validate(); err != nil {
		return Config{}, err
	}
	if cfg.IdentityBaseURL == "" {
		cfg.IdentityBaseURL = "http://127.0.0.1:8081"
	}
	if cfg.S3PresignEndpoint == "" {
		cfg.S3PresignEndpoint = cfg.S3Endpoint
	}
	return cfg, nil
}

// S3Configured reports whether LocalStack S3 env is present.
func (c Config) S3Configured() bool {
	return s3conn.Enabled(c.S3Mode, c.S3Endpoint, c.S3Bucket)
}

// DefaultPort is the local development listen port.
const DefaultPort = "8082"
