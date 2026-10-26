package listmycommunities

import (
	"context"

	"github.com/devcldkai229/glitch/services/community/internal/adapters/outbound/identityclient"
	"github.com/devcldkai229/glitch/services/community/internal/application/apperrors"
	"github.com/devcldkai229/glitch/services/community/internal/ports"
)

// Handler lists the caller's sidebar communities.
type Handler struct {
	Users ports.UserResolver
	Repo  ports.CommunityRepository
}

// Handle returns up to 200 ACTIVE memberships (§5.3).
func (h *Handler) Handle(ctx context.Context, issuer, subject string) ([]ports.SidebarRow, error) {
	userID, _, err := h.Users.Resolve(ctx, issuer, subject)
	if err != nil {
		return nil, mapResolveErr(err)
	}
	return h.Repo.ListSidebar(ctx, userID)
}

func mapResolveErr(err error) error {
	switch {
	case err == identityclient.ErrNotFound, err == identityclient.ErrInactive:
		return apperrors.ErrInactive
	case err == identityclient.ErrUnavailable:
		return apperrors.ErrUnavailable
	default:
		return err
	}
}
