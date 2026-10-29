package resolvebyoidc

import (
	"context"
	"errors"
	"strings"

	"github.com/devcldkai229/glitch/services/identity/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/identity/internal/ports"
	"github.com/google/uuid"
)

var (
	ErrNotFound     = errors.New("resolvebyoidc: not found")
	ErrInvalidInput = errors.New("resolvebyoidc: invalid input")
)

// Result is the narrow Identity projection for Community principal resolve.
type Result struct {
	ID     uuid.UUID
	Status string
}

// Handler maps (issuer, subject) → user id + status.
type Handler struct {
	Profiles ports.ProfileRepository
}

// Handle looks up the profile by OIDC pair.
func (h *Handler) Handle(ctx context.Context, issuer, subject string) (Result, error) {
	issuer = strings.TrimSpace(issuer)
	subject = strings.TrimSpace(subject)
	if issuer == "" || subject == "" {
		return Result{}, ErrInvalidInput
	}
	p, err := h.Profiles.FindByOIDCProjected(ctx, issuer, subject)
	if err != nil {
		if errors.Is(err, postgres.ErrNotFound) {
			return Result{}, ErrNotFound
		}
		return Result{}, err
	}
	return Result{ID: p.ID, Status: string(p.Status)}, nil
}
