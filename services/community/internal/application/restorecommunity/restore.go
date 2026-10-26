package restorecommunity

import (
	"context"

	"github.com/devcldkai229/glitch/services/community/internal/application/lifecycle"
	"github.com/devcldkai229/glitch/services/community/internal/ports"
	"github.com/google/uuid"
)

// Input for POST /v1/communities/{id}/restore.
type Input struct {
	Issuer          string
	Subject         string
	CommunityID     uuid.UUID
	ExpectedVersion int64
}

// Handler restores an archived community (owner only).
type Handler struct {
	Users ports.UserResolver
	Repo  ports.CommunityRepository
}

// Handle transitions ARCHIVED → ACTIVE.
func (h *Handler) Handle(ctx context.Context, in Input) (ports.CommunityHeader, error) {
	return lifecycle.Run(ctx, h.Users, h.Repo, in.Issuer, in.Subject, in.CommunityID, in.ExpectedVersion, ports.LifecycleRestore)
}
