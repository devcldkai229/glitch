package postgres

import (
	"context"
	"fmt"

	"github.com/devcldkai229/glitch/services/identity/internal/adapters/outbound/postgres/models"
	"github.com/devcldkai229/glitch/services/identity/internal/domain/session"
	"github.com/devcldkai229/glitch/services/identity/internal/ports"
	"github.com/google/uuid"
)

// SessionRepo reads identity.user_sessions_audit.
type SessionRepo struct {
	db *DB
}

// NewSessionRepo constructs a SessionRepo.
func NewSessionRepo(db *DB) *SessionRepo {
	return &SessionRepo{db: db}
}

// Columns needed for domain mapping; HTTP layer must not expose hash/IP/UA.
const sessionAuditColumns = `
	id, user_id, session_hash, device_label, started_at, last_active_at,
	revoked_at, revocation_reason, ip_prefix, user_agent_hash,
	created_at, updated_at, version
`

// ListByUser returns session audits for a user using keyset pagination.
func (r *SessionRepo) ListByUser(
	ctx context.Context,
	userID uuid.UUID,
	cursor *ports.SessionListCursor,
	limit int,
) ([]session.Audit, error) {
	if limit < 1 {
		limit = 20
	}
	q := r.db.Gorm.WithContext(ctx).
		Select(sessionAuditColumns).
		Where("user_id = ?", userID)
	if cursor != nil {
		q = q.Where("(started_at, id) < (?, ?)", cursor.StartedAt, cursor.ID)
	}
	var rows []models.UserSessionAudit
	if err := q.Order("started_at DESC, id DESC").Limit(limit).Find(&rows).Error; err != nil {
		return nil, fmt.Errorf("postgres: list session audits: %w", err)
	}
	out := make([]session.Audit, 0, len(rows))
	for _, m := range rows {
		a, err := SessionAuditFromModel(m)
		if err != nil {
			return nil, fmt.Errorf("postgres: map session audit: %w", err)
		}
		out = append(out, a)
	}
	return out, nil
}
