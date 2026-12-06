package config

import (
	"fmt"
	"net"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/devcldkai229/glitch/libs/go/platform/authcfg"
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

	// Payments go through the Payment Service (GL-ADR-059): its internal URL
	// and key; PaymentEventsKey gates its callback to us.
	PaymentBaseURL, PaymentInternalKey, PaymentEventsKey string
	// PaymentReturnURL is the web page PayOS returns the payer to.
	PaymentReturnURL string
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
		Issuer: env("AUTH_ISSUER"), ClientID: env("AUTH_CLIENT_ID"), JWKSURL: env("JWKS_URL"), JWKSCacheTTL: ttl,
		IdentityBaseURL: env("IDENTITY_INTERNAL_URL"), IdentityInternalKey: env("IDENTITY_INTERNAL_API_KEY"),
		CommunityBaseURL: env("COMMUNITY_INTERNAL_URL"), CommunityInternalKey: env("COMMUNITY_INTERNAL_API_KEY"),
		EntitlementsKey: env("SUBSCRIPTION_INTERNAL_API_KEY"), QuotaKey: env("SUBSCRIPTION_QUOTA_KEY"),
		SimulatorEnabled: env("SUBSCRIPTION_SIMULATOR") == "enabled",
		PaymentBaseURL:   env("PAYMENT_INTERNAL_URL"), PaymentInternalKey: env("PAYMENT_INTERNAL_API_KEY"),
		PaymentEventsKey: env("SUBSCRIPTION_PAYMENT_EVENTS_KEY"),
		PaymentReturnURL: env("PAYMENT_RETURN_URL"),
	}
	if err := validateInternalKey("SUBSCRIPTION_PAYMENT_EVENTS_KEY", cfg.PaymentEventsKey); err != nil {
		return Config{}, err
	}
	if cfg.PaymentReturnURL == "" {
		cfg.PaymentReturnURL = "http://localhost:3000/app/billing/return"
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
	if err := validateInternalKey("SUBSCRIPTION_INTERNAL_API_KEY", cfg.EntitlementsKey); err != nil {
		return Config{}, err
	}
	if err := validateInternalKey("SUBSCRIPTION_QUOTA_KEY", cfg.QuotaKey); err != nil {
		return Config{}, err
	}
	if cfg.EntitlementsKey != "" && cfg.EntitlementsKey == cfg.QuotaKey {
		return Config{}, fmt.Errorf("SUBSCRIPTION_INTERNAL_API_KEY and SUBSCRIPTION_QUOTA_KEY must differ")
	}
	if cfg.SimulatorEnabled && !localJWKS(cfg.JWKSURL) {
		// The simulator lets a subscriber mark their own invoice paid (free
		// premium). It is a local test tool only (security review 2026-12-06).
		return Config{}, fmt.Errorf("SUBSCRIPTION_SIMULATOR=enabled is local only: JWKS_URL must point at localhost")
	}
	if cfg.IdentityBaseURL == "" {
		cfg.IdentityBaseURL = "http://127.0.0.1:8081"
	}
	if cfg.CommunityBaseURL == "" {
		cfg.CommunityBaseURL = "http://127.0.0.1:8082"
	}
	return cfg, nil
}

// localJWKS reports whether the token issuer's JWKS is served from this
// machine (loopback, or the Docker host alias used by local Compose).
func localJWKS(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil {
		return false
	}
	host := u.Hostname()
	if host == "localhost" || host == "host.docker.internal" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// DefaultPort is the local development listen port for this service.
const DefaultPort = "8086"
