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

	// Staff realm and ops tokens (GL-ADR-068). Empty OpsIssuer disables the
	// realm: /ops and /internal/v1/ops routes answer 503.
	OpsIssuer           string   // AUTH_OPS_ISSUER (https, differs from AUTH_ISSUER)
	OpsSigningKeyFile   string   // AUTH_OPS_SIGNING_KEY_FILE (RSA PEM, outside the repo, not the user key)
	OpsPreviousKeyFiles []string // AUTH_OPS_PREVIOUS_KEY_FILES
	OpsMFAKeyFile       string   // AUTH_OPS_MFA_KEY_FILE (32-byte AES key, outside the repo)
	OpsBFFKey           string   // OPS_BFF_KEY: only the ops BFF calls /ops/auth/*
	// OPS_SERVICE_KEYS ("payment:<key>,…"): the key of each service that owns
	// /ops/v1 routes; OPS_SERVICE_URLS overrides where Identity calls back.
	OpsServiceKeys map[string]string
	OpsServiceURLs map[string]string
}

// OpsEnabled reports whether the staff realm is configured.
func (c Config) OpsEnabled() bool { return c.OpsIssuer != "" }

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
		OpsIssuer:                strings.TrimSpace(os.Getenv("AUTH_OPS_ISSUER")),
		OpsSigningKeyFile:        strings.TrimSpace(os.Getenv("AUTH_OPS_SIGNING_KEY_FILE")),
		OpsPreviousKeyFiles:      splitList(os.Getenv("AUTH_OPS_PREVIOUS_KEY_FILES")),
		OpsMFAKeyFile:            strings.TrimSpace(os.Getenv("AUTH_OPS_MFA_KEY_FILE")),
		OpsBFFKey:                strings.TrimSpace(os.Getenv("OPS_BFF_KEY")),
		OpsServiceKeys:           pairs(os.Getenv("OPS_SERVICE_KEYS"), nil),
		OpsServiceURLs: pairs(os.Getenv("OPS_SERVICE_URLS"), map[string]string{
			"community": "http://127.0.0.1:8082", "messaging": "http://127.0.0.1:8083", "subscription": "http://127.0.0.1:8086",
			"media": "http://127.0.0.1:8087", "cosmetics": "http://127.0.0.1:8091", "publishing": "http://127.0.0.1:8092",
			"broadcast": "http://127.0.0.1:8093", "commerce": "http://127.0.0.1:8094", "payment": "http://127.0.0.1:8096",
		}),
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
	if err := validateOps(cfg); err != nil {
		return Config{}, err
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

// validateOps refuses a half-configured staff realm, or one that shares the
// user realm's issuer, signing key or internal key.
func validateOps(c Config) error {
	if !c.OpsEnabled() {
		return nil
	}
	if err := authcfg.ValidateIssuer(c.OpsIssuer); err != nil {
		return fmt.Errorf("AUTH_OPS_ISSUER: %w", err)
	}
	if strings.TrimRight(c.OpsIssuer, "/") == strings.TrimRight(c.Issuer, "/") {
		return fmt.Errorf("AUTH_OPS_ISSUER must differ from AUTH_ISSUER")
	}
	if c.OpsSigningKeyFile == "" || c.OpsMFAKeyFile == "" {
		return fmt.Errorf("AUTH_OPS_SIGNING_KEY_FILE and AUTH_OPS_MFA_KEY_FILE are required with AUTH_OPS_ISSUER (run cmd/auth-keygen)")
	}
	if c.OpsSigningKeyFile == c.SigningKeyFile {
		return fmt.Errorf("AUTH_OPS_SIGNING_KEY_FILE must not be the user signing key")
	}
	if len(c.OpsBFFKey) < 32 {
		return fmt.Errorf("OPS_BFF_KEY is required with AUTH_OPS_ISSUER (at least 32 characters)")
	}
	if c.OpsBFFKey == c.InternalAPIKey {
		return fmt.Errorf("OPS_BFF_KEY must differ from IDENTITY_INTERNAL_API_KEY")
	}
	seen := map[string]bool{c.OpsBFFKey: true, c.InternalAPIKey: true}
	for service, key := range c.OpsServiceKeys {
		if len(key) < 32 || seen[key] {
			return fmt.Errorf("OPS_SERVICE_KEYS: the key of %s must be at least 32 characters and unique", service)
		}
		seen[key] = true
	}
	return nil
}

// pairs reads "name:value,name:value" over the defaults in def.
func pairs(s string, def map[string]string) map[string]string {
	out := map[string]string{}
	for k, v := range def {
		out[k] = v
	}
	for _, p := range splitList(s) {
		if name, v, ok := strings.Cut(p, ":"); ok && name != "" && v != "" {
			out[strings.TrimSpace(name)] = strings.TrimSpace(v)
		}
	}
	return out
}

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
