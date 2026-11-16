package config

import (
	"fmt"
	"os"
	"strconv"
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

	// SendRateLimit new messages per SendRateWindow per (user, channel); 5 / 5s by default.
	SendRateLimit  int
	SendRateWindow time.Duration

	Storage Storage
}

// Storage is LocalStack S3 for attachments (optional: unset → upload routes answer 503).
type Storage struct {
	Endpoint        string
	PresignEndpoint string
	Bucket          string
	Region          string
	AccessKeyID     string
	SecretAccessKey string
	PresignTTL      time.Duration
	MaxBytes        int64
}

// Configured reports whether S3 env is present.
func (s Storage) Configured() bool { return s.Endpoint != "" && s.Bucket != "" }

// LoadStorage reads S3_* and ATTACHMENT_MAX_BYTES (shared by the API and cmd/asset-scanner).
func LoadStorage() Storage {
	s := Storage{
		Endpoint:        strings.TrimSpace(os.Getenv("S3_ENDPOINT")),
		PresignEndpoint: strings.TrimSpace(os.Getenv("S3_PRESIGN_ENDPOINT")),
		Bucket:          strings.TrimSpace(os.Getenv("S3_BUCKET")),
		Region:          strings.TrimSpace(os.Getenv("S3_REGION")),
		AccessKeyID:     strings.TrimSpace(os.Getenv("S3_ACCESS_KEY_ID")),
		SecretAccessKey: strings.TrimSpace(os.Getenv("S3_SECRET_ACCESS_KEY")),
		PresignTTL:      5 * time.Minute,
		MaxBytes:        25 << 20,
	}
	if s.PresignEndpoint == "" {
		s.PresignEndpoint = s.Endpoint
	}
	if v := strings.TrimSpace(os.Getenv("S3_PRESIGN_TTL")); v != "" {
		if d, err := time.ParseDuration(v); err == nil && d > 0 {
			s.PresignTTL = d
		}
	}
	if v := strings.TrimSpace(os.Getenv("ATTACHMENT_MAX_BYTES")); v != "" {
		if n, err := strconv.ParseInt(v, 10, 64); err == nil && n > 0 {
			s.MaxBytes = n
		}
	}
	return s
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
		Storage:              LoadStorage(),
	}
	if cfg.DatabaseURL == "" {
		return Config{}, fmt.Errorf("DATABASE_URL is required")
	}
	var err error
	if cfg.SendRateLimit, err = positiveInt("SEND_RATE_LIMIT", 5); err != nil {
		return Config{}, err
	}
	if cfg.SendRateWindow, err = positiveDuration("SEND_RATE_WINDOW", 5*time.Second); err != nil {
		return Config{}, err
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

func positiveInt(name string, def int) (int, error) {
	v := strings.TrimSpace(os.Getenv(name))
	if v == "" {
		return def, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil || n <= 0 {
		return 0, fmt.Errorf("%s must be a positive integer", name)
	}
	return n, nil
}

func positiveDuration(name string, def time.Duration) (time.Duration, error) {
	v := strings.TrimSpace(os.Getenv(name))
	if v == "" {
		return def, nil
	}
	d, err := time.ParseDuration(v)
	if err != nil || d <= 0 {
		return 0, fmt.Errorf("%s must be a positive duration (e.g. 5s)", name)
	}
	return d, nil
}

// DefaultPort is the local development listen port.
const DefaultPort = "8083"
