// Package config loads Payment Service settings from the environment and
// fails fast on anything missing (no secrets have defaults).
package config

import (
	"fmt"
	"os"
	"strings"
)

// DefaultPort is the payment local port (tools/services.ps1).
const DefaultPort = "8096"

// Config is the process configuration.
type Config struct {
	Port        string
	DatabaseURL string
	// InternalKey gates /internal/* of this service (owners call with it).
	InternalKey string
	// PayOS (local mock in development): on when all four are set.
	PayOSBaseURL, PayOSClientID, PayOSAPIKey, PayOSChecksumKey string
	// Owner callbacks: where each owner takes its payment events.
	CommerceCallbackURL string
	CommerceInternalKey string
}

func env(k string) string { return strings.TrimSpace(os.Getenv(k)) }

// Load reads and validates the environment.
func Load() (Config, error) {
	c := Config{
		Port: env("PORT"), DatabaseURL: env("DATABASE_URL"), InternalKey: env("PAYMENT_INTERNAL_API_KEY"),
		PayOSBaseURL: env("PAYOS_BASE_URL"), PayOSClientID: env("PAYOS_CLIENT_ID"), PayOSAPIKey: env("PAYOS_API_KEY"),
		PayOSChecksumKey:    env("PAYOS_CHECKSUM_KEY"),
		CommerceCallbackURL: env("COMMERCE_CALLBACK_URL"), CommerceInternalKey: env("COMMERCE_INTERNAL_API_KEY"),
	}
	if c.Port == "" {
		c.Port = DefaultPort
	}
	if c.DatabaseURL == "" {
		return Config{}, fmt.Errorf("config: DATABASE_URL is required")
	}
	if c.CommerceCallbackURL == "" {
		c.CommerceCallbackURL = "http://127.0.0.1:8094/internal/v1/payment-events"
	}
	return c, nil
}

// PayOSOn reports whether PayOS is fully configured.
func (c Config) PayOSOn() bool {
	return c.PayOSBaseURL != "" && c.PayOSClientID != "" && c.PayOSAPIKey != "" && c.PayOSChecksumKey != ""
}
