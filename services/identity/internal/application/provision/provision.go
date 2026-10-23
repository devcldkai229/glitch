package provision

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/devcldkai229/glitch/services/identity/internal/application/syncprofile"
	"github.com/devcldkai229/glitch/services/identity/internal/domain/userprofile"
)

var (
	ErrInvalidInput = errors.New("provision: invalid input")
	ErrForbidden    = syncprofile.ErrForbidden
	ErrConflict     = syncprofile.ErrConflict
)

// Input is an internal idempotent provision request by OIDC unique key.
type Input struct {
	OIDCIssuer      string
	OIDCSubject     string
	PreferredHandle string
}

// Handler wraps syncprofile for service-to-service provision.
type Handler struct {
	Sync *syncprofile.Handler
}

// Handle upserts a profile keyed by (oidc_issuer, oidc_subject).
func (h *Handler) Handle(ctx context.Context, in Input) (userprofile.Profile, error) {
	issuer := strings.TrimSpace(in.OIDCIssuer)
	subject := strings.TrimSpace(in.OIDCSubject)
	if issuer == "" || subject == "" {
		return userprofile.Profile{}, ErrInvalidInput
	}
	if h.Sync == nil {
		return userprofile.Profile{}, fmt.Errorf("provision: sync handler required")
	}
	return h.Sync.Handle(ctx, syncprofile.Input{
		Issuer:          issuer,
		Subject:         subject,
		PreferredHandle: strings.TrimSpace(in.PreferredHandle),
	})
}
