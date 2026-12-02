package config

import (
	"fmt"
	"os"
	"strings"
	"time"
)

// Config holds process configuration for the Subscription API.
type Config struct {
	Port        string
	DatabaseURL string

	Issuer       string
	ClientID     string
	JWKSURL      string
	JWKSCacheTTL time.Duration

	IdentityBaseURL      string
	IdentityInternalKey  string
	CommunityBaseURL     string
	CommunityInternalKey string

	// Internal route keys (X-Glitch-Internal-Key), one per caller class.
	// Empty → that group answers 503. Set keys must be ≥ 32 characters.
	EntitlementsKey string // #13 resolve (Community, Messaging, AI, Media)
	QuotaKey        string // #14–#16 reserve/commit/release (metered callers)

	// SimulatorEnabled exposes #12 (SUBSCRIPTION_SIMULATOR=enabled). Off by default.
	SimulatorEnabled bool

	// Payments (GL-ADR-028). PayOS is enabled when all four PAYOS_* are set
	// (PAYOS_BASE_URL points at the local mock in development).
	PayOSBaseURL, PayOSClientID, PayOSAPIKey, PayOSChecksumKey string
	// CardFingerprintKey keys the saved-card fingerprint HMAC (≥ 32 chars).
	CardFingerprintKey string
	// PaymentReturnURL / PaymentCancelURL are the web pages PayOS returns to.
	PaymentReturnURL, PaymentCancelURL string
}

// MinInternalKeyLen is the shortest accepted internal key.
const MinInternalKeyLen = 32

func validateInternalKey(name, key string) error {
	if key == "" {
		return nil
	}
	if strings.HasPrefix(key, "<") || len(key) < MinInternalKeyLen {
		return fmt.Errorf("%s must be a generated secret of at least %d characters", name, MinInternalKeyLen)
	}
	return nil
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
	env := func(k string) string { return strings.TrimSpace(os.Getenv(k)) }
	cfg := Config{
		Port: port, DatabaseURL: env("DATABASE_URL"),
		Issuer: env("COGNITO_ISSUER"), ClientID: env("COGNITO_CLIENT_ID"), JWKSURL: env("JWKS_URL"), JWKSCacheTTL: ttl,
		IdentityBaseURL: env("IDENTITY_INTERNAL_URL"), IdentityInternalKey: env("IDENTITY_INTERNAL_API_KEY"),
		CommunityBaseURL: env("COMMUNITY_INTERNAL_URL"), CommunityInternalKey: env("COMMUNITY_INTERNAL_API_KEY"),
		EntitlementsKey: env("SUBSCRIPTION_INTERNAL_API_KEY"), QuotaKey: env("SUBSCRIPTION_QUOTA_KEY"),
		SimulatorEnabled: env("SUBSCRIPTION_SIMULATOR") == "enabled",
		PayOSBaseURL:     env("PAYOS_BASE_URL"), PayOSClientID: env("PAYOS_CLIENT_ID"),
		PayOSAPIKey: env("PAYOS_API_KEY"), PayOSChecksumKey: env("PAYOS_CHECKSUM_KEY"),
		CardFingerprintKey: env("PAYMENT_CARD_FINGERPRINT_KEY"),
		PaymentReturnURL:   env("PAYMENT_RETURN_URL"), PaymentCancelURL: env("PAYMENT_CANCEL_URL"),
	}
	if err := validateInternalKey("PAYMENT_CARD_FINGERPRINT_KEY", cfg.CardFingerprintKey); err != nil {
		return Config{}, err
	}
	if cfg.PaymentReturnURL == "" {
		cfg.PaymentReturnURL = "http://localhost:3000/app/billing/return"
	}
	if cfg.PaymentCancelURL == "" {
		cfg.PaymentCancelURL = cfg.PaymentReturnURL
	}
	if cfg.DatabaseURL == "" {
		return Config{}, fmt.Errorf("DATABASE_URL is required")
	}
	if cfg.Issuer == "" || cfg.ClientID == "" || cfg.JWKSURL == "" {
		return Config{}, fmt.Errorf("COGNITO_ISSUER, COGNITO_CLIENT_ID, and JWKS_URL are required")
	}
	if err := validateInternalKey("SUBSCRIPTION_INTERNAL_API_KEY", cfg.EntitlementsKey); err != nil {
		return Config{}, err
	}
	if err := validateInternalKey("SUBSCRIPTION_QUOTA_KEY", cfg.QuotaKey); err != nil {
		return Config{}, err
	}
	if cfg.EntitlementsKey != "" && cfg.EntitlementsKey == cfg.QuotaKey {
		return Config{}, fmt.Errorf("SUBSCRIPTION_INTERNAL_API_KEY and SUBSCRIPTION_QUOTA_KEY must differ")
	}
	if cfg.IdentityBaseURL == "" {
		cfg.IdentityBaseURL = "http://127.0.0.1:8081"
	}
	if cfg.CommunityBaseURL == "" {
		cfg.CommunityBaseURL = "http://127.0.0.1:8082"
	}
	return cfg, nil
}

// DefaultPort is the local development listen port for this service.
const DefaultPort = "8086"
