// Package config loads broadcast settings from the environment and fails fast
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

// DefaultPort is the broadcast local port (tools/services.ps1).
const DefaultPort = "8093"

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

	// Live video path (GL-ADR-040).
	LiveKitURL, LiveKitKey, LiveKitSecret string
	// GrantSecret signs playback grants and live-lane tickets (LIVE_GRANT_SECRET, ≥ 32 bytes).
	GrantSecret  string
	RTMPBase     string // rtmp://mediamtx:1935 (Egress pushes inside the Docker network)
	HLSBase      string // http://hls.localhost (what players load)
	EdgeURL      string // http://127.0.0.1 (Traefik; the ready probe goes through it)
	RedisLiveURL string // redis://127.0.0.1:6380/0 (live lane bus)
	LiveWSURL    string // ws://live.localhost/live/ws (what viewers dial; Traefik -> lane replicas)
	// WebRTCMaxViewers: low-latency viewer cap (LIVE_WEBRTC_MAX_VIEWERS, default 100, 0 = off).
	WebRTCMaxViewers int
	// MaxConcurrent caps broadcasts on air at once (LIVE_MAX_CONCURRENT,
	// default 4 locally: each one is an Egress composite; 0 = no cap).
	MaxConcurrent int
	// FFmpegPath grabs Live Discovery thumbnails (LIVE_FFMPEG_PATH, default
	// "ffmpeg" on PATH; LIVE_THUMBNAILS=off turns thumbnails off).
	FFmpegPath string
	Thumbnails bool
}

func env(k string) string { return strings.TrimSpace(os.Getenv(k)) }

// Load reads and validates the environment.
func Load() (Config, error) {
	c := Config{
		Port: env("PORT"), DatabaseURL: env("DATABASE_URL"), RedisURL: env("REDIS_URL"), DBMaxConns: 20,
		Issuer: env("AUTH_ISSUER"), ClientID: env("AUTH_CLIENT_ID"), JWKSURL: env("JWKS_URL"),
		JWKSCacheTTL: time.Hour, InternalKey: env("BROADCAST_INTERNAL_API_KEY"),
		IdentityBaseURL: env("IDENTITY_INTERNAL_URL"), IdentityInternalKey: env("IDENTITY_INTERNAL_API_KEY"),
		CommunityBaseURL: env("COMMUNITY_INTERNAL_URL"), CommunityInternalKey: env("COMMUNITY_INTERNAL_API_KEY"),
		MediaBaseURL: env("MEDIA_INTERNAL_URL"), MediaInternalKey: env("MEDIA_INTERNAL_API_KEY"),
		BroadcastBaseURL: env("BROADCAST_INTERNAL_URL"), BroadcastInternalKey: env("BROADCAST_INTERNAL_API_KEY"),
		LiveKitURL: env("LIVEKIT_API_URL"), LiveKitKey: env("LIVEKIT_API_KEY"), LiveKitSecret: env("LIVEKIT_API_SECRET"),
		GrantSecret: env("LIVE_GRANT_SECRET"), RTMPBase: env("LIVE_RTMP_BASE"), HLSBase: env("LIVE_HLS_BASE"),
		EdgeURL: env("LIVE_EDGE_URL"), RedisLiveURL: env("REDIS_LIVE_URL"),
	}
	if c.RTMPBase == "" {
		c.RTMPBase = "rtmp://mediamtx:1935"
	}
	if c.HLSBase == "" {
		c.HLSBase = "http://hls.localhost"
	}
	if c.EdgeURL == "" {
		c.EdgeURL = "http://127.0.0.1"
	}
	c.LiveWSURL = env("LIVE_WS_URL")
	c.FFmpegPath = env("LIVE_FFMPEG_PATH")
	c.Thumbnails = !strings.EqualFold(env("LIVE_THUMBNAILS"), "off")
	c.WebRTCMaxViewers = 100
	if raw := env("LIVE_WEBRTC_MAX_VIEWERS"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 0 || n > 100 {
			return Config{}, fmt.Errorf("config: LIVE_WEBRTC_MAX_VIEWERS must be 0..100 (the stage room holds 100 viewers)")
		}
		c.WebRTCMaxViewers = n
	}
	c.MaxConcurrent = 4
	if raw := env("LIVE_MAX_CONCURRENT"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 0 || n > 10000 {
			return Config{}, fmt.Errorf("config: LIVE_MAX_CONCURRENT must be 0..10000")
		}
		c.MaxConcurrent = n
	}
	if c.LiveWSURL == "" {
		// Through Traefik (live.localhost): the edge spreads viewers over the lane replicas.
		c.LiveWSURL = "ws://live.localhost/live/ws"
	}
	if c.RedisLiveURL == "" {
		c.RedisLiveURL = "redis://127.0.0.1:6380/0"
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
