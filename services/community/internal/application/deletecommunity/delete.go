package deletecommunity

import (
	"context"

	"github.com/devcldkai229/glitch/services/community/internal/application/apperrors"
	"github.com/devcldkai229/glitch/services/community/internal/application/lifecycle"
	"github.com/devcldkai229/glitch/services/community/internal/auth"
	"github.com/devcldkai229/glitch/services/community/internal/ports"
	"github.com/google/uuid"
)

// Input for DELETE /v1/communities/{id}.
type Input struct {
	Issuer          string
	Subject         string
	AuthTime        int64
	CommunityID     uuid.UUID
	ExpectedVersion int64
}

// Handler soft-deletes a community (owner + recent re-auth).
type Handler struct {
	Users ports.UserResolver
	Repo  ports.CommunityRepository
}

// Handle finalizes soft-delete (DELETED + deleted_at) in one TX.
func (h *Handler) Handle(ctx context.Context, in Input) (ports.CommunityHeader, error) {
	p := auth.Principal{Issuer: in.Issuer, Subject: in.Subject, AuthTime: in.AuthTime}
	if !auth.RequireRecentAuth(p, apperrors.DeleteReauthWindow) {
		return ports.CommunityHeader{}, apperrors.ErrReauthRequired
	}
	return lifecycle.Run(ctx, h.Users, h.Repo, in.Issuer, in.Subject, in.CommunityID, in.ExpectedVersion, ports.LifecycleDelete)
}
