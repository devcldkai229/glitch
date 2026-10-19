package session

import (
	"net/netip"
	"time"

	"github.com/google/uuid"
)

// Audit records application session revocation hints (not OIDC tokens).
type Audit struct {
	ID               uuid.UUID
	UserID           uuid.UUID
	SessionHash      []byte
	DeviceLabel      *string
	StartedAt        time.Time
	LastActiveAt     *time.Time
	RevokedAt        *time.Time
	RevocationReason *string
	IPPrefix         *netip.Prefix
	UserAgentHash    []byte
	CreatedAt        time.Time
	UpdatedAt        time.Time
	Version          int64
}
