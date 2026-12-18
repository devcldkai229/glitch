package config

import (
	"fmt"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/devcldkai229/glitch/libs/go/platform/authcfg"
)

// Config holds process configuration for the Notification binaries.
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

	RedisURL string

	SQSEndpoint        string
	SQSRegion          string
	SQSQueueURL        string
	SQSAccessKeyID     string
	SQSSecretAccessKey string

	// Mobile push (GL-ADR-069). PushEnabled=false keeps the dispatcher off;
	// deliveries still queue.
	PushEnabled     bool
	ExpoPushURL     string
	ExpoAccessToken string
}

// MinInternalKeyLen is the shortest accepted internal key.
const MinInternalKeyLen = 32

func validateKey(name, key string) error {
	if key == "" {
		return nil
	}
	if strings.HasPrefix(key, "<") || len(key) < MinInternalKeyLen {
		return fmt.Errorf("%s must be a generated secret of at least %d characters", name, MinInternalKeyLen)
	}
	return nil
}

// Load reads the environment. API binaries need the auth settings; workers do not
// (requireAuth=false).
func Load(defaultPort string, requireAuth bool) (Config, error) {
	env := func(k string) string { return strings.TrimSpace(os.Getenv(k)) }
	port := env("PORT")
	if port == "" {
		port = defaultPort
	}
	ttl := 5 * time.Minute
	if v := env("JWKS_CACHE_TTL"); v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			ttl = d
		}
	}
	cfg := Config{
		Port: port, DatabaseURL: env("DATABASE_URL"),
		Issuer: env("AUTH_ISSUER"), ClientID: env("AUTH_CLIENT_ID"), JWKSURL: env("JWKS_URL"), JWKSCacheTTL: ttl,
		IdentityBaseURL: env("IDENTITY_INTERNAL_URL"), IdentityInternalKey: env("IDENTITY_INTERNAL_API_KEY"),
		CommunityBaseURL: env("COMMUNITY_INTERNAL_URL"), CommunityInternalKey: env("COMMUNITY_INTERNAL_API_KEY"),
		RedisURL:    env("REDIS_URL"),
		SQSEndpoint: env("SQS_ENDPOINT"), SQSRegion: env("SQS_REGION"), SQSQueueURL: env("SQS_QUEUE_URL"),
		SQSAccessKeyID: env("SQS_ACCESS_KEY_ID"), SQSSecretAccessKey: env("SQS_SECRET_ACCESS_KEY"),
	}
	if cfg.DatabaseURL == "" {
		return Config{}, fmt.Errorf("DATABASE_URL is required")
	}
	switch strings.ToLower(env("NOTIFICATION_PUSH_ENABLED")) {
	case "", "0", "false", "no":
	case "1", "true", "yes":
		cfg.PushEnabled = true
	default:
		return Config{}, fmt.Errorf("NOTIFICATION_PUSH_ENABLED must be true or false")
	}
	cfg.ExpoPushURL = env("EXPO_PUSH_URL")
	if err := checkExpoURL(cfg.ExpoPushURL); err != nil {
		return Config{}, err
	}
	cfg.ExpoAccessToken = env("EXPO_PUSH_ACCESS_TOKEN")
	if strings.HasPrefix(cfg.ExpoAccessToken, "<") {
		cfg.ExpoAccessToken = "" // placeholder from .env.example
	}
	if requireAuth && (cfg.Issuer == "" || cfg.ClientID == "" || cfg.JWKSURL == "") {
		return Config{}, fmt.Errorf("AUTH_ISSUER, AUTH_CLIENT_ID, and JWKS_URL are required")
	}
	if cfg.Issuer != "" || cfg.JWKSURL != "" {
		if err := (authcfg.Settings{Issuer: cfg.Issuer, ClientID: cfg.ClientID, JWKSURL: cfg.JWKSURL}).Validate(); err != nil {
			return Config{}, err
		}
	}
	if err := validateKey("IDENTITY_INTERNAL_API_KEY", cfg.IdentityInternalKey); err != nil {
		return Config{}, err
	}
	if err := validateKey("COMMUNITY_INTERNAL_API_KEY", cfg.CommunityInternalKey); err != nil {
		return Config{}, err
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
const DefaultPort = "8085"

// checkExpoURL keeps device tokens and the Expo access token on Expo's host:
// https and exp.host only (empty = the client default).
func checkExpoURL(raw string) error {
	if raw == "" {
		return nil
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Hostname() != "exp.host" || u.User != nil {
		return fmt.Errorf("EXPO_PUSH_URL must be https://exp.host/...")
	}
	return nil
}
