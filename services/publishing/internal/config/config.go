// Package config loads publishing settings from the environment and fails fast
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

// DefaultPort is the publishing local port (tools/services.ps1).
const DefaultPort = "8092"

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

	// Glint media: LocalStack S3 or real S3 (S3_MODE=aws).
	// No endpoint (LocalStack) or no bucket: uploads off.
	S3Mode             string
	S3Profile          string
	S3Endpoint         string
	S3Region           string
	S3QuarantineBucket string
	S3Bucket           string
	S3AccessKeyID      string
	S3SecretAccessKey  string
}

func env(k string) string { return strings.TrimSpace(os.Getenv(k)) }

// Load reads and validates the environment.
func Load() (Config, error) {
	c := Config{
		Port: env("PORT"), DatabaseURL: env("DATABASE_URL"), RedisURL: env("REDIS_URL"), DBMaxConns: 20,
		Issuer: env("AUTH_ISSUER"), ClientID: env("AUTH_CLIENT_ID"), JWKSURL: env("JWKS_URL"),
		JWKSCacheTTL: time.Hour, InternalKey: env("PUBLISHING_INTERNAL_API_KEY"),
		IdentityBaseURL: env("IDENTITY_INTERNAL_URL"), IdentityInternalKey: env("IDENTITY_INTERNAL_API_KEY"),
		CommunityBaseURL: env("COMMUNITY_INTERNAL_URL"), CommunityInternalKey: env("COMMUNITY_INTERNAL_API_KEY"),
		MediaBaseURL: env("MEDIA_INTERNAL_URL"), MediaInternalKey: env("MEDIA_INTERNAL_API_KEY"),
		BroadcastBaseURL: env("BROADCAST_INTERNAL_URL"), BroadcastInternalKey: env("BROADCAST_INTERNAL_API_KEY"),
		S3Mode: env("S3_MODE"), S3Profile: env("S3_AWS_PROFILE"),
		S3Endpoint: env("S3_ENDPOINT"), S3Region: env("S3_REGION"), S3QuarantineBucket: env("S3_QUARANTINE_BUCKET"),
		S3Bucket: env("S3_BUCKET"), S3AccessKeyID: env("S3_ACCESS_KEY_ID"), S3SecretAccessKey: env("S3_SECRET_ACCESS_KEY"),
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
