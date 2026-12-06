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

// Config holds process configuration for the Identity API.
type Config struct {
	Port        string
	DatabaseURL string

	// Token issuer (GL-ADR-065): Identity signs the access tokens itself.
	Issuer           string        // AUTH_ISSUER (https identifier, exact iss)
	ClientID         string        // AUTH_CLIENT_ID (exact client_id)
	SigningKeyFile   string        // AUTH_SIGNING_KEY_FILE (RSA PEM, outside the repo)
	PreviousKeyFiles []string      // AUTH_PREVIOUS_KEY_FILES (comma-separated, still verified)
	AccessTTL        time.Duration // AUTH_ACCESS_TTL, default 15m
	RefreshTTL       time.Duration // AUTH_REFRESH_TTL, default 720h
	PublicJWKSURL    string        // AUTH_PUBLIC_JWKS_URL, advertised in the discovery document

	// Google sign-in (optional; all three Google values or none).
	GoogleClientID     string
	GoogleClientSecret string
	GoogleRedirectURL  string // default http://localhost:<port>/auth/oauth/google/callback
	GoogleHostedDomain string // optional: only accounts of this Workspace domain (signed hd claim)
	WebBaseURL         string // WEB_BASE_URL, where the callback sends the browser (default http://localhost:3000)

	// SMTP for verification and reset codes (Mailpit in dev).
	SMTPAddr     string
	SMTPFrom     string
	SMTPUsername string
	SMTPPassword string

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

// Load reads configuration from the environment. Issuer settings and a signing key are required.
func Load(defaultPort string) (Config, error) {
	port := os.Getenv("PORT")
	if port == "" {
		port = defaultPort
	}

	accessTTL, err := durationEnv("AUTH_ACCESS_TTL", 15*time.Minute, time.Minute, time.Hour)
	if err != nil {
		return Config{}, err
	}
	refreshTTL, err := durationEnv("AUTH_REFRESH_TTL", 30*24*time.Hour, time.Hour, 90*24*time.Hour)
	if err != nil {
		return Config{}, err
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
		Issuer:                   strings.TrimSpace(os.Getenv("AUTH_ISSUER")),
		ClientID:                 strings.TrimSpace(os.Getenv("AUTH_CLIENT_ID")),
		SigningKeyFile:           strings.TrimSpace(os.Getenv("AUTH_SIGNING_KEY_FILE")),
		PreviousKeyFiles:         splitList(os.Getenv("AUTH_PREVIOUS_KEY_FILES")),
		AccessTTL:                accessTTL,
		RefreshTTL:               refreshTTL,
		PublicJWKSURL:            strings.TrimSpace(os.Getenv("AUTH_PUBLIC_JWKS_URL")),
		GoogleClientID:           strings.TrimSpace(os.Getenv("GOOGLE_CLIENT_ID")),
		GoogleClientSecret:       strings.TrimSpace(os.Getenv("GOOGLE_CLIENT_SECRET")),
		GoogleRedirectURL:        strings.TrimSpace(os.Getenv("GOOGLE_REDIRECT_URL")),
		GoogleHostedDomain:       strings.TrimSpace(os.Getenv("GOOGLE_HOSTED_DOMAIN")),
		WebBaseURL:               strings.TrimRight(strings.TrimSpace(os.Getenv("WEB_BASE_URL")), "/"),
		SMTPAddr:                 strings.TrimSpace(os.Getenv("SMTP_ADDR")),
		SMTPFrom:                 strings.TrimSpace(os.Getenv("SMTP_FROM")),
		SMTPUsername:             strings.TrimSpace(os.Getenv("SMTP_USERNAME")),
		SMTPPassword:             os.Getenv("SMTP_PASSWORD"),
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
	if err := authcfg.ValidateIssuer(cfg.Issuer); err != nil {
		return Config{}, err
	}
	if cfg.ClientID == "" {
		return Config{}, fmt.Errorf("AUTH_CLIENT_ID is required")
	}
	if cfg.SigningKeyFile == "" {
		return Config{}, fmt.Errorf("AUTH_SIGNING_KEY_FILE is required (run tools/auth-keygen)")
	}
	if cfg.PublicJWKSURL == "" {
		cfg.PublicJWKSURL = "http://localhost:" + port + "/.well-known/jwks.json"
	}
	if err := authcfg.ValidateJWKSURL(cfg.PublicJWKSURL); err != nil {
		return Config{}, err
	}
	if cfg.WebBaseURL == "" {
		cfg.WebBaseURL = "http://localhost:3000"
	}
	if cfg.GoogleClientID != "" || cfg.GoogleClientSecret != "" {
		if cfg.GoogleClientID == "" || cfg.GoogleClientSecret == "" {
			return Config{}, fmt.Errorf("GOOGLE_CLIENT_ID and GOOGLE_CLIENT_SECRET are set together")
		}
		if cfg.GoogleRedirectURL == "" {
			cfg.GoogleRedirectURL = "http://localhost:" + port + "/auth/oauth/google/callback"
		}
	}
	if cfg.SMTPAddr != "" && cfg.SMTPFrom == "" {
		cfg.SMTPFrom = "GLITCH <no-reply@glitch.local>"
	}
	if cfg.S3PresignEndpoint == "" {
		cfg.S3PresignEndpoint = cfg.S3Endpoint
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

// GoogleConfigured reports whether Google sign-in is enabled.
func (c Config) GoogleConfigured() bool { return c.GoogleClientID != "" && c.GoogleClientSecret != "" }

// SMTPConfigured reports whether verification and reset codes can be emailed over SMTP.
func (c Config) SMTPConfigured() bool { return c.SMTPAddr != "" }

func durationEnv(key string, def, lo, hi time.Duration) (time.Duration, error) {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return def, nil
	}
	d, err := time.ParseDuration(v)
	if err != nil || d < lo || d > hi {
		return 0, fmt.Errorf("%s must be a duration between %s and %s", key, lo, hi)
	}
	return d, nil
}

func splitList(v string) []string {
	var out []string
	for _, p := range strings.Split(v, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// DefaultPort is the local development listen port for this service.
const DefaultPort = "8081"
