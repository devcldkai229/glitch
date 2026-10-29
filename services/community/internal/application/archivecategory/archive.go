package archivecategory

import (
	"context"
	"time"

	"github.com/devcldkai229/glitch/services/community/internal/application/apperrors"
	"github.com/devcldkai229/glitch/services/community/internal/application/createcategory"
	"github.com/devcldkai229/glitch/services/community/internal/ports"
	"github.com/google/uuid"
)

// Input for DELETE /v1/communities/{id}/categories/{catId} (#36).
type Input struct {
	Issuer      string
	Subject     string
	CommunityID uuid.UUID
	CategoryID  uuid.UUID
}

// Result indicates idempotent archive.
type Result struct {
	AlreadyArchived bool
}

// Handler archives a category.
type Handler struct {
	Users ports.UserResolver
	Repo  ports.CommunityRepository
}

// Handle requires MANAGE_CHANNELS; already ARCHIVED → 204 idempotent.
func (h *Handler) Handle(ctx context.Context, in Input) (Result, error) {
	if in.CommunityID == uuid.Nil || in.CategoryID == uuid.Nil {
		return Result{}, apperrors.ErrInvalidInput
	}
	userID, err := createcategory.RequireManageChannels(ctx, h.Users, h.Repo, in.Issuer, in.Subject, in.CommunityID)
	if err != nil {
		return Result{}, err
	}
	already, err := h.Repo.ArchiveCategory(ctx, ports.ArchiveCategoryInput{
		CommunityID: in.CommunityID, CategoryID: in.CategoryID,
		ActorUserID: userID, AuditID: uuid.Must(uuid.NewV7()), OutboxID: uuid.Must(uuid.NewV7()),
		Now: time.Now().UTC(),
	})
	if err != nil {
		return Result{}, createcategory.MapRepoErr(err)
	}
	return Result{AlreadyArchived: already}, nil
}
