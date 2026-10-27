package previewinvite

import (
	"context"
	"errors"
	"strings"

	"github.com/devcldkai229/glitch/services/community/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/community/internal/application/apperrors"
	"github.com/devcldkai229/glitch/services/community/internal/domain/invite"
	"github.com/devcldkai229/glitch/services/community/internal/ports"
)

// Input for GET /v1/invites/{code} (#49) — public.
type Input struct {
	Code string
}

// Handler previews invite metadata before redeem.
type Handler struct {
	Repo ports.CommunityRepository
}

// Handle hashes the code and returns community preview; invalid → INVITE_INVALID.
func (h *Handler) Handle(ctx context.Context, in Input) (ports.InvitePreview, error) {
	code := strings.TrimSpace(in.Code)
	if code == "" {
		return ports.InvitePreview{}, apperrors.ErrInviteInvalid
	}
	hash := invite.HashCode(code)
	out, err := h.Repo.GetInvitePreview(ctx, hash)
	if err != nil {
		if errors.Is(err, postgres.ErrInviteInvalid) {
			return ports.InvitePreview{}, apperrors.ErrInviteInvalid
		}
		return ports.InvitePreview{}, err
	}
	return out, nil
}
