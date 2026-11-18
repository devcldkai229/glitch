// Package batchget serves #27 POST /internal/v1/messages/batch-get for
// Notification (click-through) and Search. Messaging does not check ACL here:
// the caller must recheck the viewer's channel permission before showing
// content (plan §3.7, GL-ADR-010). moderation_state is returned unredacted so
// the caller can skip non-VISIBLE messages.
package batchget

import (
	"context"

	"github.com/devcldkai229/glitch/services/messaging/internal/application/apperrors"
	"github.com/devcldkai229/glitch/services/messaging/internal/domain/message"
	"github.com/devcldkai229/glitch/services/messaging/internal/ports"
	"github.com/google/uuid"
)

// MaxIDs bounds one request.
const MaxIDs = 100

// Reader loads raw rows by id.
type Reader interface {
	BatchGet(ctx context.Context, ids []uuid.UUID) ([]message.Message, error)
}

// Enricher builds the shared DTO.
type Enricher interface {
	Enrich(ctx context.Context, viewerID uuid.UUID, msgs []message.Message) ([]ports.MessageDTO, error)
}

// Handler answers #27.
type Handler struct {
	Repo     Reader
	Messages Enricher
}

// Handle returns the DTOs that exist, in request order; missing ids are omitted.
func (h *Handler) Handle(ctx context.Context, ids []uuid.UUID) ([]ports.MessageDTO, error) {
	if len(ids) == 0 || len(ids) > MaxIDs {
		return nil, apperrors.ErrInvalidInput
	}
	order := make(map[uuid.UUID]int, len(ids))
	uniq := make([]uuid.UUID, 0, len(ids))
	for _, id := range ids {
		if id == uuid.Nil {
			return nil, apperrors.ErrInvalidInput
		}
		if _, dup := order[id]; dup {
			continue
		}
		order[id] = len(uniq)
		uniq = append(uniq, id)
	}
	rows, err := h.Repo.BatchGet(ctx, uniq)
	if err != nil {
		return nil, err
	}
	// Request order: callers render in the order they asked for.
	sorted := make([]message.Message, 0, len(rows))
	slots := make([]*message.Message, len(uniq))
	for i := range rows {
		if j, ok := order[rows[i].ID]; ok {
			slots[j] = &rows[i]
		}
	}
	for _, m := range slots {
		if m != nil {
			sorted = append(sorted, *m)
		}
	}
	// No viewer: reactions carry counts only (me=false).
	dtos, err := h.Messages.Enrich(ctx, uuid.Nil, sorted)
	if err != nil {
		return nil, err
	}
	if dtos == nil {
		dtos = []ports.MessageDTO{}
	}
	return dtos, nil
}
