package listauditlog

import (
	"context"
	"errors"
	"strings"

	"github.com/devcldkai229/glitch/services/community/internal/adapters/outbound/identityclient"
	"github.com/devcldkai229/glitch/services/community/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/community/internal/application/apperrors"
	"github.com/devcldkai229/glitch/services/community/internal/domain/role"
	"github.com/devcldkai229/glitch/services/community/internal/ports"
	"github.com/google/uuid"
)

// Input for GET /v1/communities/{id}/audit-log (#56).
type Input struct {
	Issuer       string
	Subject      string
	CommunityID  uuid.UUID
	ResourceType *string
	Cursor       *ports.AuditLogCursor
	Limit        int
}

// Handler lists access_policy_audit entries.
type Handler struct {
	Users ports.UserResolver
	Repo  ports.CommunityRepository
}

// Handle requires VIEW_AUDIT_LOG (owner gets AllBits).
func (h *Handler) Handle(ctx context.Context, in Input) ([]ports.AuditLogRow, error) {
	if in.CommunityID == uuid.Nil {
		return nil, apperrors.ErrInvalidInput
	}
	limit := in.Limit
	if limit <= 0 {
		limit = 50
	}
	if limit > 100 {
		limit = 100
	}

	userID, _, err := h.Users.Resolve(ctx, in.Issuer, in.Subject)
	if err != nil {
		return nil, mapResolveErr(err)
	}

	header, mem, roles, err := h.Repo.GetHeaderBatch(ctx, in.CommunityID.String(), true, userID)
	if err != nil {
		if errors.Is(err, postgres.ErrNotFound) {
			return nil, apperrors.ErrNotFound
		}
		return nil, err
	}
	if header.State != "ACTIVE" {
		return nil, apperrors.ErrNotFound
	}
	isOwner := header.OwnerUserID == userID
	isMember := mem.Found && mem.Status == "ACTIVE"
	if !isOwner && !isMember {
		return nil, apperrors.ErrNotMember
	}
	perms := role.EvaluateBase(header.OwnerUserID, userID, roles)
	if !isOwner && !perms.Has(role.BitViewAuditLog) {
		return nil, apperrors.ErrForbidden
	}

	var resourceType *string
	if in.ResourceType != nil {
		rt := strings.TrimSpace(*in.ResourceType)
		if rt != "" {
			resourceType = &rt
		}
	}
	return h.Repo.ListAuditLog(ctx, in.CommunityID, resourceType, in.Cursor, limit)
}

func mapResolveErr(err error) error {
	switch {
	case errors.Is(err, identityclient.ErrInactive):
		return apperrors.ErrInactive
	case errors.Is(err, identityclient.ErrUnavailable):
		return apperrors.ErrUnavailable
	default:
		return err
	}
}
