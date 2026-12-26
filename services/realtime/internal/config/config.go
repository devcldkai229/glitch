// Package config loads Realtime gateway configuration from the environment.
package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/devcldkai229/glitch/libs/go/platform/authcfg"
)

// DefaultPort is the local port for the Realtime service.
const DefaultPort = "8084"

// Config is the Realtime runtime configuration. Defaults follow realtime-api-plan §5
// (starting values to measure, not benchmarked limits).
type Config struct {
	Port string

	Issuer       string
	ClientID     string
	JWKSURL      string
	JWKSCacheTTL time.Duration

	IdentityBaseURL      string
	IdentityInternalKey  string
	CommunityBaseURL     string
	CommunityInternalKey string

	RedisURL string

	// WSPublicURL is returned with a ticket (the browser-facing WS endpoint).
	WSPublicURL string
	// AllowedOrigins are host patterns accepted on the WS handshake (coder/websocket OriginPatterns).
	AllowedOrigins []string

	TicketTTL    time.Duration
	SendQueue    int
	MaxFrame     int64
	MaxSubs      int
	Heartbeat    time.Duration
	IdleTimeout  time.Duration
	DrainTimeout time.Duration

	// AdmissionRate is new WebSocket connections per second per node (FR-042);
	// the burst equals the rate. Beyond it a handshake closes with 4429.
	AdmissionRate int
	// InternalKey gates /internal/v1/* (empty = those routes answer 503).
	InternalKey string
}

// Load reads env and fails fast on missing required values.
func Load(defaultPort string) (Config, error) {
	cfg := Config{
		Port:                 envOr("PORT", defaultPort),
		Issuer:               strings.TrimSpace(os.Getenv("AUTH_ISSUER")),
		ClientID:             strings.TrimSpace(os.Getenv("AUTH_CLIENT_ID")),
		JWKSURL:              strings.TrimSpace(os.Getenv("JWKS_URL")),
		JWKSCacheTTL:         durationOr("JWKS_CACHE_TTL", 5*time.Minute),
		IdentityBaseURL:      envOr("IDENTITY_INTERNAL_URL", "http://127.0.0.1:8081"),
		IdentityInternalKey:  strings.TrimSpace(os.Getenv("IDENTITY_INTERNAL_API_KEY")),
		CommunityBaseURL:     envOr("COMMUNITY_INTERNAL_URL", "http://127.0.0.1:8082"),
		CommunityInternalKey: strings.TrimSpace(os.Getenv("COMMUNITY_INTERNAL_API_KEY")),
		RedisURL:             strings.TrimSpace(os.Getenv("REDIS_URL")),
		WSPublicURL:          envOr("WS_PUBLIC_URL", "ws://api.localhost/realtime/ws"),
		AllowedOrigins:       splitList(envOr("WS_ALLOWED_ORIGINS", "localhost:3000")),
		TicketTTL:            durationOr("WS_TICKET_TTL", 30*time.Second),
		SendQueue:            intOr("WS_SEND_QUEUE", 256),
		MaxFrame:             int64(intOr("WS_MAX_FRAME_BYTES", 16<<10)),
		MaxSubs:              intOr("WS_MAX_SUBS", 100),
		Heartbeat:            durationOr("WS_HEARTBEAT", 30*time.Second),
		IdleTimeout:          durationOr("WS_IDLE_TIMEOUT", 75*time.Second),
		DrainTimeout:         durationOr("WS_DRAIN_TIMEOUT", 15*time.Second),
		AdmissionRate:        intOr("WS_ADMISSION_RATE", 500),
		InternalKey:          strings.TrimSpace(os.Getenv("REALTIME_INTERNAL_API_KEY")),
	}
	if cfg.Issuer == "" || cfg.ClientID == "" || cfg.JWKSURL == "" {
		return Config{}, fmt.Errorf("AUTH_ISSUER, AUTH_CLIENT_ID, and JWKS_URL are required")
	}
	if err := (authcfg.Settings{Issuer: cfg.Issuer, ClientID: cfg.ClientID, JWKSURL: cfg.JWKSURL}).Validate(); err != nil {
		return Config{}, err
	}
	if cfg.RedisURL == "" {
		return Config{}, fmt.Errorf("REDIS_URL is required (tickets and fan-out)")
	}
	if cfg.SendQueue < 1 || cfg.MaxSubs < 1 || cfg.MaxFrame < 1024 || cfg.IdleTimeout <= cfg.Heartbeat || cfg.AdmissionRate < 1 {
		return Config{}, fmt.Errorf("invalid WS limits (queue, subs, frame >= 1KiB, idle > heartbeat, admission rate >= 1)")
	}
	return cfg, nil
}

func envOr(key, def string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return def
}

func intOr(key string, def int) int {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return def
}

func durationOr(key string, def time.Duration) time.Duration {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			return d
		}
	}
	return def
}

func splitList(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}
