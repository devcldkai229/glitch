package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/devcldkai229/glitch/libs/go/platform/s3conn"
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

	// Object storage: LocalStack S3 or real S3 (S3_MODE=aws); optional.
	S3Mode            string // S3_MODE: localstack (default) or aws
	S3Profile         string // S3_AWS_PROFILE (aws mode)
	S3Endpoint        string
	S3PresignEndpoint string
	S3Bucket          string
	S3Region          string
	S3AccessKeyID     string
	S3SecretAccessKey string
	S3PresignTTL      time.Duration

	// Resend transactional email (temp password after forgot-password confirm).
	ResendAPIKey    string
	ResendFromEmail string

	// Shared secret for POST /internal/* (service-to-service). Empty disables those routes.
	InternalAPIKey string

	// Trusted privacy policy label stamped on consent-relevant preference changes.
	PrivacyPolicyVersion string

	// Grace period before a SCHEDULED deletion may be claimed by the deletion worker.
	AccountDeletionGraceDays int

	// Community internal API (#61 ownership guard on deletion requests).
	CommunityInternalURL string
	CommunityInternalKey string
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

	s3TTL := 5 * time.Minute
	if v := os.Getenv("S3_PRESIGN_TTL"); v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			s3TTL = d
		} else if secs, err := strconv.Atoi(v); err == nil {
			s3TTL = time.Duration(secs) * time.Second
		}
	}

	cfg := Config{
		Port:                     port,
		DatabaseURL:              strings.TrimSpace(os.Getenv("DATABASE_URL")),
		Region:                   strings.TrimSpace(os.Getenv("COGNITO_REGION")),
		UserPoolID:               strings.TrimSpace(os.Getenv("COGNITO_USER_POOL_ID")),
		ClientID:                 strings.TrimSpace(os.Getenv("COGNITO_CLIENT_ID")),
		Issuer:                   strings.TrimSpace(os.Getenv("COGNITO_ISSUER")),
		JWKSURL:                  strings.TrimSpace(os.Getenv("JWKS_URL")),
		JWKSCacheTTL:             ttl,
		S3Mode:                   strings.TrimSpace(os.Getenv("S3_MODE")),
		S3Profile:                strings.TrimSpace(os.Getenv("S3_AWS_PROFILE")),
		S3Endpoint:               strings.TrimSpace(os.Getenv("S3_ENDPOINT")),
		S3PresignEndpoint:        strings.TrimSpace(os.Getenv("S3_PRESIGN_ENDPOINT")),
		S3Bucket:                 strings.TrimSpace(os.Getenv("S3_BUCKET")),
		S3Region:                 strings.TrimSpace(os.Getenv("S3_REGION")),
		S3AccessKeyID:            strings.TrimSpace(os.Getenv("S3_ACCESS_KEY_ID")),
		S3SecretAccessKey:        strings.TrimSpace(os.Getenv("S3_SECRET_ACCESS_KEY")),
		S3PresignTTL:             s3TTL,
		ResendAPIKey:             strings.TrimSpace(os.Getenv("RESEND_API_KEY")),
		ResendFromEmail:          strings.TrimSpace(os.Getenv("RESEND_FROM_EMAIL")),
		InternalAPIKey:           strings.TrimSpace(os.Getenv("IDENTITY_INTERNAL_API_KEY")),
		PrivacyPolicyVersion:     strings.TrimSpace(os.Getenv("PRIVACY_POLICY_VERSION")),
		AccountDeletionGraceDays: 30,
		CommunityInternalURL:     strings.TrimRight(strings.TrimSpace(os.Getenv("COMMUNITY_INTERNAL_URL")), "/"),
		CommunityInternalKey:     strings.TrimSpace(os.Getenv("COMMUNITY_INTERNAL_API_KEY")),
	}
	if cfg.PrivacyPolicyVersion == "" {
		cfg.PrivacyPolicyVersion = "2026-01-01"
	}
	if v := strings.TrimSpace(os.Getenv("ACCOUNT_DELETION_GRACE_DAYS")); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > 365 {
			return Config{}, fmt.Errorf("ACCOUNT_DELETION_GRACE_DAYS must be 1..365")
		}
		cfg.AccountDeletionGraceDays = n
	}

	if cfg.DatabaseURL == "" {
		return Config{}, fmt.Errorf("DATABASE_URL is required")
	}
	if err := cfg.resolveJWKS(); err != nil {
		return Config{}, err
	}
	if cfg.S3PresignEndpoint == "" {
		cfg.S3PresignEndpoint = cfg.S3Endpoint
	}
	if cfg.S3Region == "" {
		cfg.S3Region = cfg.Region
	}
	if cfg.S3Region == "" {
		cfg.S3Region = "ap-southeast-1"
	}
	return cfg, nil
}

// S3Configured reports whether LocalStack S3 env is present.
func (c Config) S3Configured() bool {
	return s3conn.Enabled(c.S3Mode, c.S3Endpoint, c.S3Bucket)
}

// ResendConfigured reports whether Resend can send transactional mail.
func (c Config) ResendConfigured() bool {
	return c.ResendAPIKey != "" && c.ResendFromEmail != ""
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
