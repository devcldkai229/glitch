// Package config loads commerce settings from the environment and fails fast
// on anything missing (no secrets have defaults).
package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/devcldkai229/glitch/libs/go/platform/authcfg"
)

// DefaultPort is the commerce local port (tools/services.ps1).
const DefaultPort = "8094"

// Config is the process configuration.
type Config struct {
	Port        string
	DatabaseURL string
	// DBMaxConns bounds the pgx pool (DB_MAX_CONNS, default 20). Two replicas
	// of a service share the cluster's max_connections, so keep it explicit.
	DBMaxConns int32
	RedisURL   string

	Issuer       string
	ClientID     string
	JWKSURL      string
	JWKSCacheTTL time.Duration

	// InternalKey gates /internal/* routes of this service.
	InternalKey string

	IdentityBaseURL      string
	IdentityInternalKey  string
	CommunityBaseURL     string
	CommunityInternalKey string
	MediaBaseURL         string
	MediaInternalKey     string
	BroadcastBaseURL     string
	BroadcastInternalKey string
	CosmeticsBaseURL     string
	CosmeticsInternalKey string
	// RedisLiveURL: the live lane Redis the outbox relay publishes gift frames to.
	RedisLiveURL string
	// Payment Service (GL-ADR-053): Coin top-ups are collected there.
	PaymentBaseURL, PaymentInternalKey string
	// Deprecated (moved to the Payment Service, GL-ADR-053); ignored.
	// PayOS for Coin top-ups (GL-ADR-043): enabled when all four PAYOS_* are
	// set (PAYOS_BASE_URL is the local mock in development).
	PayOSBaseURL, PayOSClientID, PayOSAPIKey, PayOSChecksumKey string
	// TopupReturnURL is the web page PayOS sends the buyer back to.
	TopupReturnURL string
}

func env(k string) string { return strings.TrimSpace(os.Getenv(k)) }

// Load reads and validates the environment.
func Load() (Config, error) {
	c := Config{
		Port: env("PORT"), DatabaseURL: env("DATABASE_URL"), RedisURL: env("REDIS_URL"), DBMaxConns: 20,
		Issuer: env("AUTH_ISSUER"), ClientID: env("AUTH_CLIENT_ID"), JWKSURL: env("JWKS_URL"),
		JWKSCacheTTL: time.Hour, InternalKey: env("COMMERCE_INTERNAL_API_KEY"),
		IdentityBaseURL: env("IDENTITY_INTERNAL_URL"), IdentityInternalKey: env("IDENTITY_INTERNAL_API_KEY"),
		CommunityBaseURL: env("COMMUNITY_INTERNAL_URL"), CommunityInternalKey: env("COMMUNITY_INTERNAL_API_KEY"),
		MediaBaseURL: env("MEDIA_INTERNAL_URL"), MediaInternalKey: env("MEDIA_INTERNAL_API_KEY"),
		BroadcastBaseURL: env("BROADCAST_INTERNAL_URL"), BroadcastInternalKey: env("BROADCAST_INTERNAL_API_KEY"),
		CosmeticsBaseURL: env("COSMETICS_INTERNAL_URL"), CosmeticsInternalKey: env("COSMETICS_INTERNAL_API_KEY"),
		RedisLiveURL: env("REDIS_LIVE_URL"),
		PayOSBaseURL: env("PAYOS_BASE_URL"), PayOSClientID: env("PAYOS_CLIENT_ID"),
		PayOSAPIKey: env("PAYOS_API_KEY"), PayOSChecksumKey: env("PAYOS_CHECKSUM_KEY"),
		TopupReturnURL: env("TOPUP_RETURN_URL"),
		PaymentBaseURL: env("PAYMENT_INTERNAL_URL"), PaymentInternalKey: env("PAYMENT_INTERNAL_API_KEY"),
	}
	if c.TopupReturnURL == "" {
		c.TopupReturnURL = "http://localhost:3000/app/wallet/topup/return"
	}
	if c.Port == "" {
		c.Port = DefaultPort
	}
	if raw := env("DB_MAX_CONNS"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 2 || n > 200 {
			return Config{}, fmt.Errorf("config: DB_MAX_CONNS must be 2..200")
		}
		c.DBMaxConns = int32(n)
	}
	var missing []string
	for k, v := range map[string]string{
		"DATABASE_URL": c.DatabaseURL, "AUTH_ISSUER": c.Issuer, "AUTH_CLIENT_ID": c.ClientID, "JWKS_URL": c.JWKSURL,
	} {
		if v == "" || strings.Contains(v, "<") {
			missing = append(missing, k)
		}
	}
	if len(missing) > 0 {
		return Config{}, fmt.Errorf("config: missing or placeholder: %s", strings.Join(missing, ", "))
	}
	if err := (authcfg.Settings{Issuer: c.Issuer, ClientID: c.ClientID, JWKSURL: c.JWKSURL}).Validate(); err != nil {
		return Config{}, fmt.Errorf("config: %w", err)
	}
	return c, nil
}
