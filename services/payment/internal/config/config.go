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
	CommerceCallbackURL     string
	CommerceInternalKey     string
	SubscriptionCallbackURL string
	SubscriptionInternalKey string
	// CardFingerprintKey keys saved cards' HMAC fingerprint (GL-ADR-059).
	CardFingerprintKey string
	// Event bus (Notification): SNS topic of payment.* events; off when empty.
	EventsTopicARN                     string
	SNSEndpoint                        string
	AWSRegion                          string
	SNSAccessKeyID, SNSSecretAccessKey string
}

func env(k string) string { return strings.TrimSpace(os.Getenv(k)) }

// Load reads and validates the environment.
func Load() (Config, error) {
	c := Config{
		Port: env("PORT"), DatabaseURL: env("DATABASE_URL"), InternalKey: env("PAYMENT_INTERNAL_API_KEY"),
		PayOSBaseURL: env("PAYOS_BASE_URL"), PayOSClientID: env("PAYOS_CLIENT_ID"), PayOSAPIKey: env("PAYOS_API_KEY"),
		PayOSChecksumKey:    env("PAYOS_CHECKSUM_KEY"),
		CommerceCallbackURL: env("COMMERCE_CALLBACK_URL"), CommerceInternalKey: env("COMMERCE_INTERNAL_API_KEY"),
		SubscriptionCallbackURL: env("SUBSCRIPTION_CALLBACK_URL"), SubscriptionInternalKey: env("SUBSCRIPTION_PAYMENT_EVENTS_KEY"),
		CardFingerprintKey: env("PAYMENT_CARD_FINGERPRINT_KEY"),
		EventsTopicARN:     env("SNS_TOPIC_ARN"), SNSEndpoint: env("SNS_ENDPOINT"), AWSRegion: env("SNS_REGION"),
		SNSAccessKeyID: env("SNS_ACCESS_KEY_ID"), SNSSecretAccessKey: env("SNS_SECRET_ACCESS_KEY"),
	}
	if c.SubscriptionCallbackURL == "" {
		c.SubscriptionCallbackURL = "http://127.0.0.1:8086/internal/v1/payment-events"
	}
	if c.AWSRegion == "" {
		c.AWSRegion = "ap-southeast-1"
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

// BusOn reports whether payment events also go to the event bus.
func (c Config) BusOn() bool { return c.EventsTopicARN != "" }

// PayOSOn reports whether PayOS is fully configured.
func (c Config) PayOSOn() bool {
	return c.PayOSBaseURL != "" && c.PayOSClientID != "" && c.PayOSAPIKey != "" && c.PayOSChecksumKey != ""
}
