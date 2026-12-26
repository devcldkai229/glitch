package config

import (
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/devcldkai229/glitch/libs/go/platform/authcfg"
	"github.com/devcldkai229/glitch/libs/go/platform/s3conn"
)

// Config holds process configuration for the Messaging API.
type Config struct {
	Port        string
	DatabaseURL string

	Issuer       string
	ClientID     string
	JWKSURL      string
	JWKSCacheTTL time.Duration

	IdentityBaseURL     string
	IdentityInternalKey string

	CommunityBaseURL     string
	CommunityInternalKey string

	// Internal route keys (X-Glitch-Internal-Key), one per caller class so the
	// internet-facing BFF never holds a destructive key. Empty → that route group
	// answers 503. Set keys must be ≥ 32 characters and not a placeholder.
	InternalAPIKey     string // read: #26 last-seq, #27 batch-get (BFF, Notification)
	ContentDeletionKey string // #28 (Identity account-deletion workflow only)
	RetentionKey       string // retention jobs (Community only)
	BotKey             string // assistant bot messages (QA service only, AI-3)
	LensKey            string // channel attachments and CLEAN presign (Lens only, AI-9)
	ModerationKey      string // AI findings and hiding (Moderation only, GL-ADR-070)

	// RedisURL is optional; empty disables Redis-backed limits and relay pub (fail-open).
	RedisURL string

	// SendRateLimit new messages per SendRateWindow per (user, channel); 5 / 5s by default.
	SendRateLimit  int
	SendRateWindow time.Duration

	Storage Storage
}

// Storage is LocalStack S3 for attachments (optional: unset → upload routes answer 503).
type Storage struct {
	Mode            string // S3_MODE: localstack (default) or aws
	Profile         string // S3_AWS_PROFILE (aws mode)
	Endpoint        string
	PresignEndpoint string
	Bucket          string
	Region          string
	AccessKeyID     string
	SecretAccessKey string
	PresignTTL      time.Duration
	MaxBytes        int64
	// StickerPublicBaseURL (STICKER_PUBLIC_BASE_URL) is the CDN origin of the
	// public bucket holding stickers/...; empty streams stickers through the API.
	StickerPublicBaseURL string
}

// ValidateStickerBase checks STICKER_PUBLIC_BASE_URL: empty, or an absolute
// https URL without path, query or fragment (http only for localhost).
func (s Storage) ValidateStickerBase() error {
	if s.StickerPublicBaseURL == "" {
		return nil
	}
	u, err := url.Parse(s.StickerPublicBaseURL)
	if err != nil || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || (u.Path != "" && u.Path != "/") {
		return fmt.Errorf("STICKER_PUBLIC_BASE_URL must be an origin like https://dxxxx.cloudfront.net")
	}
	local := u.Hostname() == "localhost" || u.Hostname() == "127.0.0.1"
	if u.Scheme != "https" && !(u.Scheme == "http" && local) {
		return fmt.Errorf("STICKER_PUBLIC_BASE_URL must use https")
	}
	return nil
}

// Configured reports whether S3 env is present.
func (s Storage) Configured() bool { return s3conn.Enabled(s.Mode, s.Endpoint, s.Bucket) }

// LoadStorage reads S3_* and ATTACHMENT_MAX_BYTES (shared by the API and cmd/asset-scanner).
func LoadStorage() Storage {
	s := Storage{
		Mode:                 strings.TrimSpace(os.Getenv("S3_MODE")),
		Profile:              strings.TrimSpace(os.Getenv("S3_AWS_PROFILE")),
		Endpoint:             strings.TrimSpace(os.Getenv("S3_ENDPOINT")),
		PresignEndpoint:      strings.TrimSpace(os.Getenv("S3_PRESIGN_ENDPOINT")),
		Bucket:               strings.TrimSpace(os.Getenv("S3_BUCKET")),
		Region:               strings.TrimSpace(os.Getenv("S3_REGION")),
		AccessKeyID:          strings.TrimSpace(os.Getenv("S3_ACCESS_KEY_ID")),
		SecretAccessKey:      strings.TrimSpace(os.Getenv("S3_SECRET_ACCESS_KEY")),
		PresignTTL:           5 * time.Minute,
		MaxBytes:             25 << 20,
		StickerPublicBaseURL: strings.TrimRight(strings.TrimSpace(os.Getenv("STICKER_PUBLIC_BASE_URL")), "/"),
	}
	if s.PresignEndpoint == "" {
		s.PresignEndpoint = s.Endpoint
	}
	if v := strings.TrimSpace(os.Getenv("S3_PRESIGN_TTL")); v != "" {
		if d, err := time.ParseDuration(v); err == nil && d > 0 {
			s.PresignTTL = d
		}
	}
	if v := strings.TrimSpace(os.Getenv("ATTACHMENT_MAX_BYTES")); v != "" {
		if n, err := strconv.ParseInt(v, 10, 64); err == nil && n > 0 {
			s.MaxBytes = n
		}
	}
	return s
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
	cfg := Config{
		Port:                 port,
		DatabaseURL:          strings.TrimSpace(os.Getenv("DATABASE_URL")),
		Issuer:               strings.TrimSpace(os.Getenv("AUTH_ISSUER")),
		ClientID:             strings.TrimSpace(os.Getenv("AUTH_CLIENT_ID")),
		JWKSURL:              strings.TrimSpace(os.Getenv("JWKS_URL")),
		JWKSCacheTTL:         ttl,
		IdentityBaseURL:      strings.TrimSpace(os.Getenv("IDENTITY_INTERNAL_URL")),
		IdentityInternalKey:  strings.TrimSpace(os.Getenv("IDENTITY_INTERNAL_API_KEY")),
		CommunityBaseURL:     strings.TrimSpace(os.Getenv("COMMUNITY_INTERNAL_URL")),
		CommunityInternalKey: strings.TrimSpace(os.Getenv("COMMUNITY_INTERNAL_API_KEY")),
		InternalAPIKey:       strings.TrimSpace(os.Getenv("MESSAGING_INTERNAL_API_KEY")),
		ContentDeletionKey:   strings.TrimSpace(os.Getenv("MESSAGING_CONTENT_DELETION_KEY")),
		RetentionKey:         strings.TrimSpace(os.Getenv("MESSAGING_RETENTION_KEY")),
		BotKey:               strings.TrimSpace(os.Getenv("MESSAGING_BOT_KEY")),
		LensKey:              strings.TrimSpace(os.Getenv("MESSAGING_LENS_KEY")),
		ModerationKey:        strings.TrimSpace(os.Getenv("MESSAGING_MODERATION_KEY")),
		RedisURL:             strings.TrimSpace(os.Getenv("REDIS_URL")),
		Storage:              LoadStorage(),
	}
	if cfg.DatabaseURL == "" {
		return Config{}, fmt.Errorf("DATABASE_URL is required")
	}
	var err error
	if cfg.SendRateLimit, err = positiveInt("SEND_RATE_LIMIT", 5); err != nil {
		return Config{}, err
	}
	if cfg.SendRateWindow, err = positiveDuration("SEND_RATE_WINDOW", 5*time.Second); err != nil {
		return Config{}, err
	}
	if cfg.Issuer == "" || cfg.ClientID == "" || cfg.JWKSURL == "" {
		return Config{}, fmt.Errorf("AUTH_ISSUER, AUTH_CLIENT_ID, and JWKS_URL are required")
	}
	if err := (authcfg.Settings{Issuer: cfg.Issuer, ClientID: cfg.ClientID, JWKSURL: cfg.JWKSURL}).Validate(); err != nil {
		return Config{}, err
	}
	for name, key := range map[string]string{
		"MESSAGING_INTERNAL_API_KEY":     cfg.InternalAPIKey,
		"MESSAGING_CONTENT_DELETION_KEY": cfg.ContentDeletionKey,
		"MESSAGING_RETENTION_KEY":        cfg.RetentionKey,
		"MESSAGING_BOT_KEY":              cfg.BotKey,
		"MESSAGING_LENS_KEY":             cfg.LensKey,
		"MESSAGING_MODERATION_KEY":       cfg.ModerationKey,
	} {
		if err := validateInternalKey(name, key); err != nil {
			return Config{}, err
		}
	}
	if cfg.InternalAPIKey != "" && (cfg.InternalAPIKey == cfg.ContentDeletionKey || cfg.InternalAPIKey == cfg.RetentionKey || cfg.InternalAPIKey == cfg.BotKey) {
		return Config{}, fmt.Errorf("MESSAGING_INTERNAL_API_KEY must differ from the deletion, retention and bot keys")
	}
	if cfg.LensKey != "" && (cfg.LensKey == cfg.InternalAPIKey || cfg.LensKey == cfg.ContentDeletionKey || cfg.LensKey == cfg.RetentionKey || cfg.LensKey == cfg.BotKey) {
		return Config{}, fmt.Errorf("MESSAGING_LENS_KEY must differ from every other internal key")
	}
	for _, other := range []string{cfg.InternalAPIKey, cfg.ContentDeletionKey, cfg.RetentionKey, cfg.BotKey, cfg.LensKey} {
		if cfg.ModerationKey != "" && cfg.ModerationKey == other {
			return Config{}, fmt.Errorf("MESSAGING_MODERATION_KEY must differ from every other internal key")
		}
	}
	if cfg.IdentityBaseURL == "" {
		cfg.IdentityBaseURL = "http://127.0.0.1:8081"
	}
	if cfg.CommunityBaseURL == "" {
		cfg.CommunityBaseURL = "http://127.0.0.1:8082"
	}
	return cfg, nil
}

func positiveInt(name string, def int) (int, error) {
	v := strings.TrimSpace(os.Getenv(name))
	if v == "" {
		return def, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil || n <= 0 {
		return 0, fmt.Errorf("%s must be a positive integer", name)
	}
	return n, nil
}

func positiveDuration(name string, def time.Duration) (time.Duration, error) {
	v := strings.TrimSpace(os.Getenv(name))
	if v == "" {
		return def, nil
	}
	d, err := time.ParseDuration(v)
	if err != nil || d <= 0 {
		return 0, fmt.Errorf("%s must be a positive duration (e.g. 5s)", name)
	}
	return d, nil
}

// MinInternalKeyLen is the shortest accepted internal key (e.g. openssl rand -hex 16 = 32 chars).
const MinInternalKeyLen = 32

// validateInternalKey allows an empty key (route group disabled) and rejects
// short keys and unedited .env.example placeholders.
func validateInternalKey(name, key string) error {
	if key == "" {
		return nil
	}
	if strings.HasPrefix(key, "<") || len(key) < MinInternalKeyLen {
		return fmt.Errorf("%s must be a generated secret of at least %d characters", name, MinInternalKeyLen)
	}
	return nil
}

// DefaultPort is the local development listen port.
const DefaultPort = "8083"
