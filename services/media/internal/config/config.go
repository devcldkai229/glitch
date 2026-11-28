// Package config loads Media Control settings from the environment and fails
// fast on anything missing (no secrets have defaults).
package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

// DefaultPort is Media Control's local port (tools/services.ps1).
const DefaultPort = "8087"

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
	// InternalKey gates Media's own /internal/v1 reads (Cosmetics voice-join
	// effect, GL-ADR-036). Empty: those routes answer 503.
	InternalKey string

	// LiveKit: private RoomService URL, API key/secret (signing), and the
	// browser-facing signaling URL (through the Traefik RTC edge).
	LiveKitAPIURL    string
	LiveKitAPIKey    string
	LiveKitAPISecret string
	LiveKitPublicURL string

	ReconcileEvery time.Duration

	// Per-room video caps (MEDIA_MAX_CAMERA / MEDIA_MAX_SCREEN, default 8 / 2).
	MaxCamera int
	MaxScreen int
}

func env(k string) string { return strings.TrimSpace(os.Getenv(k)) }

// Load reads and validates the environment.
func Load() (Config, error) {
	c := Config{
		Port: env("PORT"), DatabaseURL: env("DATABASE_URL"), RedisURL: env("REDIS_URL"),
		Issuer: env("COGNITO_ISSUER"), ClientID: env("COGNITO_CLIENT_ID"), JWKSURL: env("JWKS_URL"),
		JWKSCacheTTL:    time.Hour,
		IdentityBaseURL: env("IDENTITY_INTERNAL_URL"), IdentityInternalKey: env("IDENTITY_INTERNAL_API_KEY"),
		CommunityBaseURL: env("COMMUNITY_INTERNAL_URL"), CommunityInternalKey: env("COMMUNITY_INTERNAL_API_KEY"),
		InternalKey:   env("MEDIA_INTERNAL_API_KEY"),
		LiveKitAPIURL: env("LIVEKIT_API_URL"), LiveKitAPIKey: env("LIVEKIT_API_KEY"),
		LiveKitAPISecret: env("LIVEKIT_API_SECRET"), LiveKitPublicURL: env("LIVEKIT_PUBLIC_URL"),
		ReconcileEvery: 10 * time.Second,
	}
	if c.Port == "" {
		c.Port = DefaultPort
	}
	if c.JWKSURL == "" && c.Issuer != "" {
		c.JWKSURL = strings.TrimRight(c.Issuer, "/") + "/.well-known/jwks.json"
	}
	for k, dst := range map[string]*int{"MEDIA_MAX_CAMERA": &c.MaxCamera, "MEDIA_MAX_SCREEN": &c.MaxScreen} {
		if v := env(k); v != "" {
			n, err := strconv.Atoi(v)
			if err != nil || n < 0 || n > 25 {
				return Config{}, fmt.Errorf("config: %s must be 0..25", k)
			}
			*dst = n
		}
	}
	if v := env("RECONCILE_EVERY"); v != "" {
		if d, err := time.ParseDuration(v); err == nil && d >= time.Second {
			c.ReconcileEvery = d
		}
	}
	var missing []string
	for k, v := range map[string]string{
		"DATABASE_URL": c.DatabaseURL, "COGNITO_ISSUER": c.Issuer, "COGNITO_CLIENT_ID": c.ClientID,
		"IDENTITY_INTERNAL_URL": c.IdentityBaseURL, "IDENTITY_INTERNAL_API_KEY": c.IdentityInternalKey,
		"COMMUNITY_INTERNAL_URL": c.CommunityBaseURL, "COMMUNITY_INTERNAL_API_KEY": c.CommunityInternalKey,
		"LIVEKIT_API_URL": c.LiveKitAPIURL, "LIVEKIT_API_KEY": c.LiveKitAPIKey,
		"LIVEKIT_API_SECRET": c.LiveKitAPISecret, "LIVEKIT_PUBLIC_URL": c.LiveKitPublicURL,
	} {
		if v == "" || strings.Contains(v, "<") {
			missing = append(missing, k)
		}
	}
	if len(missing) > 0 {
		return Config{}, fmt.Errorf("config: missing or placeholder: %s", strings.Join(missing, ", "))
	}
	if !strings.HasPrefix(c.Issuer, "https://") {
		return Config{}, fmt.Errorf("config: COGNITO_ISSUER must be https")
	}
	return c, nil
}
