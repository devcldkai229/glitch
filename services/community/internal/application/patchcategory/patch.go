package patchcategory

import (
	"context"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/devcldkai229/glitch/services/community/internal/application/apperrors"
	"github.com/devcldkai229/glitch/services/community/internal/application/createcategory"
	"github.com/devcldkai229/glitch/services/community/internal/ports"
	"github.com/google/uuid"
)

// Input for PATCH /v1/communities/{id}/categories/{catId} (#35).
type Input struct {
	Issuer          string
	Subject         string
	CommunityID     uuid.UUID
	CategoryID      uuid.UUID
	ExpectedVersion int64
	Name            *string
	BeforeID        *uuid.UUID
	AfterID         *uuid.UUID
}

// Handler patches a category.
type Handler struct {
	Users ports.UserResolver
	Repo  ports.CommunityRepository
}

// Handle requires MANAGE_CHANNELS + OCC.
func (h *Handler) Handle(ctx context.Context, in Input) (ports.CategoryRow, error) {
	if in.CommunityID == uuid.Nil || in.CategoryID == uuid.Nil || in.ExpectedVersion < 1 {
		return ports.CategoryRow{}, apperrors.ErrInvalidInput
	}
	if in.Name == nil && in.BeforeID == nil && in.AfterID == nil {
		return ports.CategoryRow{}, apperrors.ErrInvalidInput
	}
	var namePtr *string
	if in.Name != nil {
		n := strings.TrimSpace(*in.Name)
		if n == "" || utf8.RuneCountInString(n) > 120 {
			return ports.CategoryRow{}, apperrors.ErrInvalidInput
		}
		namePtr = &n
	}
	userID, err := createcategory.RequireManageChannels(ctx, h.Users, h.Repo, in.Issuer, in.Subject, in.CommunityID)
	if err != nil {
		return ports.CategoryRow{}, err
	}
	out, err := h.Repo.PatchCategory(ctx, ports.PatchCategoryInput{
		CommunityID: in.CommunityID, CategoryID: in.CategoryID, ExpectedVersion: in.ExpectedVersion,
		Name: namePtr, BeforeID: in.BeforeID, AfterID: in.AfterID,
		ActorUserID: userID, AuditID: uuid.Must(uuid.NewV7()), OutboxID: uuid.Must(uuid.NewV7()),
		Now: time.Now().UTC(),
	})
	if err != nil {
		return ports.CategoryRow{}, createcategory.MapRepoErr(err)
	}
	return out, nil
}
