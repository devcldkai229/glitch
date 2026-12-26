// Package config loads cosmetics settings from the environment and fails
// fast on anything missing (no secrets have defaults).
package config

import (
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/devcldkai229/glitch/libs/go/platform/authcfg"
)

// DefaultPort is the cosmetics local port (tools/services.ps1).
const DefaultPort = "8091"

// Config is the process configuration.
type Config struct {
	Port        string
	DatabaseURL string
	RedisURL    string

	Issuer       string
	ClientID     string
	JWKSURL      string
	JWKSCacheTTL time.Duration

	IdentityBaseURL      string
	IdentityInternalKey  string
	CommunityBaseURL     string
	CommunityInternalKey string
	MessagingBaseURL     string
	MessagingInternalKey string
	// Media internal read for the voice-join entrance (GL-ADR-036). Empty: off.
	MediaBaseURL     string
	MediaInternalKey string
	// InternalKey gates /internal/* (Commerce reads gift effects, GL-ADR-042).
	InternalKey string

	// SyncCatalog upserts the embedded launch catalog at start-up (default on).
	SyncCatalog bool

	// Designer Studio asset storage: LocalStack S3 or real S3 (S3_MODE=aws).
	// No endpoint (LocalStack) or no bucket: uploads off.
	S3Mode            string
	S3Profile         string
	S3Endpoint        string
	S3Bucket          string
	S3Region          string
	S3AccessKeyID     string
	S3SecretAccessKey string
}

func env(k string) string { return strings.TrimSpace(os.Getenv(k)) }

// Load reads and validates the environment.
func Load() (Config, error) {
	c := Config{
		Port: env("PORT"), DatabaseURL: env("DATABASE_URL"), RedisURL: env("REDIS_URL"),
		Issuer: env("AUTH_ISSUER"), ClientID: env("AUTH_CLIENT_ID"), JWKSURL: env("JWKS_URL"),
		JWKSCacheTTL:    time.Hour,
		IdentityBaseURL: env("IDENTITY_INTERNAL_URL"), IdentityInternalKey: env("IDENTITY_INTERNAL_API_KEY"),
		CommunityBaseURL: env("COMMUNITY_INTERNAL_URL"), CommunityInternalKey: env("COMMUNITY_INTERNAL_API_KEY"),
		MessagingBaseURL: env("MESSAGING_INTERNAL_URL"), MessagingInternalKey: env("MESSAGING_INTERNAL_API_KEY"),
		MediaBaseURL: env("MEDIA_INTERNAL_URL"), MediaInternalKey: env("MEDIA_INTERNAL_API_KEY"),
		InternalKey: env("COSMETICS_INTERNAL_API_KEY"),
		SyncCatalog: env("COSMETICS_SYNC_CATALOG") != "0",
		S3Mode:      env("S3_MODE"), S3Profile: env("S3_AWS_PROFILE"),
		S3Endpoint: env("S3_ENDPOINT"), S3Bucket: env("S3_BUCKET"), S3Region: env("S3_REGION"),
		S3AccessKeyID: env("S3_ACCESS_KEY_ID"), S3SecretAccessKey: env("S3_SECRET_ACCESS_KEY"),
	}
	if c.Port == "" {
		c.Port = DefaultPort
	}
	var missing []string
	for k, v := range map[string]string{
		"DATABASE_URL": c.DatabaseURL, "AUTH_ISSUER": c.Issuer, "AUTH_CLIENT_ID": c.ClientID, "JWKS_URL": c.JWKSURL,
		"IDENTITY_INTERNAL_URL": c.IdentityBaseURL, "IDENTITY_INTERNAL_API_KEY": c.IdentityInternalKey,
		"COMMUNITY_INTERNAL_URL": c.CommunityBaseURL, "COMMUNITY_INTERNAL_API_KEY": c.CommunityInternalKey,
		"MESSAGING_INTERNAL_URL": c.MessagingBaseURL, "MESSAGING_INTERNAL_API_KEY": c.MessagingInternalKey,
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
