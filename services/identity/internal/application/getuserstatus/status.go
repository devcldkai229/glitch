package getuserstatus

import (
	"context"
	"errors"
	"time"

	"github.com/devcldkai229/glitch/services/identity/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/identity/internal/ports"
	"github.com/google/uuid"
)

var (
	ErrNotFound     = errors.New("getuserstatus: not found")
	ErrInvalidInput = errors.New("getuserstatus: invalid input")
)

// Result is a narrow authoritative Identity status projection.
type Result struct {
	ID        uuid.UUID
	Status    string
	UpdatedAt time.Time
	Version   int64
}

// Handler loads application account status for internal callers.
type Handler struct {
	Profiles ports.ProfileRepository
}

// Handle returns status by primary key without private reasons.
func (h *Handler) Handle(ctx context.Context, id uuid.UUID) (Result, error) {
	if id == uuid.Nil {
		return Result{}, ErrInvalidInput
	}
	p, err := h.Profiles.FindStatusByID(ctx, id)
	if err != nil {
		if errors.Is(err, postgres.ErrNotFound) {
			return Result{}, ErrNotFound
		}
		return Result{}, err
	}
	return Result{
		ID:        p.ID,
		Status:    string(p.Status),
		UpdatedAt: p.UpdatedAt,
		Version:   p.Version,
	}, nil
}
