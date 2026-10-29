package discovercommunities

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"time"

	"github.com/devcldkai229/glitch/services/community/internal/adapters/outbound/identityclient"
	"github.com/devcldkai229/glitch/services/community/internal/application/apperrors"
	"github.com/devcldkai229/glitch/services/community/internal/ports"
	"github.com/google/uuid"
)

// Handler lists public communities newest-first (D5).
type Handler struct {
	Users ports.UserResolver
	Repo  ports.CommunityRepository
}

type cursorPayload struct {
	CreatedAt time.Time `json:"t"`
	ID        string    `json:"id"`
}

// Handle returns discover rows and an opaque next cursor when more may exist.
// Guest (empty issuer/subject) is allowed — PUBLIC ACTIVE communities only via Repo.Discover.
// When authenticated, Resolve still gates inactive Identity accounts.
func (h *Handler) Handle(ctx context.Context, issuer, subject, rawCursor string, limit int) ([]ports.DiscoverRow, string, error) {
	if issuer != "" && subject != "" {
		if _, _, err := h.Users.Resolve(ctx, issuer, subject); err != nil {
			return nil, "", mapResolveErr(err)
		}
	}
	var cur *ports.DiscoverCursor
	if rawCursor != "" {
		decoded, err := base64.RawURLEncoding.DecodeString(rawCursor)
		if err != nil {
			return nil, "", apperrors.ErrInvalidInput
		}
		var p cursorPayload
		if err := json.Unmarshal(decoded, &p); err != nil {
			return nil, "", apperrors.ErrInvalidInput
		}
		id, err := uuid.Parse(p.ID)
		if err != nil {
			return nil, "", apperrors.ErrInvalidInput
		}
		cur = &ports.DiscoverCursor{CreatedAt: p.CreatedAt, ID: id}
	}
	rows, err := h.Repo.Discover(ctx, limit, cur)
	if err != nil {
		return nil, "", err
	}
	next := ""
	if len(rows) > 0 && (limit <= 0 || len(rows) >= limit || (limit > 50 && len(rows) >= 20)) {
		// Emit next cursor when page is full.
		pageSize := limit
		if pageSize <= 0 || pageSize > 50 {
			pageSize = 20
		}
		if len(rows) >= pageSize {
			last := rows[len(rows)-1]
			b, _ := json.Marshal(cursorPayload{CreatedAt: last.CreatedAt, ID: last.ID.String()})
			next = base64.RawURLEncoding.EncodeToString(b)
		}
	}
	return rows, next, nil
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
