package postgres

import (
	"context"

	"github.com/devcldkai229/glitch/services/messaging/internal/ports"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Reactor list (#11): a PK gate (message belongs to the channel) and a keyset
// page of MX-3 idx_message_reactions_reactors (message_id, emoji_key, user_id)
// WHERE active — an Index Only Scan in index order, no Sort, in one batch.
const (
	ReactorGateSQL = `
		SELECT EXISTS (SELECT 1 FROM messaging.messages WHERE id = $1 AND channel_id = $2)`
	ListReactorsSQL = `
		SELECT user_id FROM messaging.message_reactions
		WHERE message_id = $1 AND emoji_key = $2 AND active AND user_id > $3
		ORDER BY user_id
		LIMIT $4`
)

var _ ports.ReactorReader = (*ReactionRepo)(nil)

// ListReactors implements ports.ReactorReader.
func (r *ReactionRepo) ListReactors(ctx context.Context, channelID, messageID uuid.UUID, key string, after uuid.UUID, limit int) (bool, []uuid.UUID, error) {
	batch := &pgx.Batch{}
	batch.Queue(ReactorGateSQL, messageID, channelID)
	batch.Queue(ListReactorsSQL, messageID, key, after, limit)
	br := r.pool.SendBatch(ctx, batch)
	defer br.Close()
	var found bool
	if err := br.QueryRow().Scan(&found); err != nil {
		return false, nil, err
	}
	rows, err := br.Query()
	if err != nil {
		return false, nil, err
	}
	defer rows.Close()
	if !found {
		return false, nil, nil
	}
	users := []uuid.UUID{}
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			return false, nil, err
		}
		users = append(users, id)
	}
	return true, users, rows.Err()
}
