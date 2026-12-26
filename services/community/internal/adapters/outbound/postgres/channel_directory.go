package postgres

import (
	"context"
	"errors"

	"github.com/devcldkai229/glitch/services/community/internal/ports"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Access paths: communities by PK; channels by uq_channels_community_id
// (community_id, id) prefix. Both run in one pipelined batch (1 RTT).
const (
	directoryCommunitySQL = `
		SELECT state, settings FROM community.communities
		WHERE id = $1 AND deleted_at IS NULL`
	directoryChannelsSQL = `
		SELECT id, state, category_id FROM community.channels
		WHERE community_id = $1 AND state <> 'DELETED'
		ORDER BY id`
)

// PublicCommunities filters ids to ACTIVE, PUBLIC, non-deleted communities
// (PK probes). Publishing uses it for COMMUNITY Glints with audience PUBLIC.
func (r *CommunityRepo) PublicCommunities(ctx context.Context, ids []uuid.UUID) ([]uuid.UUID, error) {
	rows, err := r.pool.Query(ctx, `SELECT id FROM community.communities
		WHERE id = ANY($1) AND visibility = 'PUBLIC' AND state = 'ACTIVE' AND deleted_at IS NULL`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []uuid.UUID{}
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// ListCommunityIDs pages live communities by primary key (service jobs that
// visit every community).
func (r *CommunityRepo) ListCommunityIDs(ctx context.Context, after uuid.UUID, limit int) ([]uuid.UUID, error) {
	rows, err := r.pool.Query(ctx, `SELECT id FROM community.communities
		WHERE id > $1 AND deleted_at IS NULL ORDER BY id LIMIT $2`, after, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
}

// LoadCommunityChannels implements ports.ChannelDirectory.
func (r *CommunityRepo) LoadCommunityChannels(ctx context.Context, communityID uuid.UUID) (ports.CommunityChannels, bool, error) {
	batch := &pgx.Batch{}
	batch.Queue(directoryCommunitySQL, communityID)
	batch.Queue(directoryChannelsSQL, communityID)
	br := r.pool.SendBatch(ctx, batch)
	defer br.Close()

	var out ports.CommunityChannels
	var settings []byte
	err := br.QueryRow().Scan(&out.CommunityState, &settings)
	if errors.Is(err, pgx.ErrNoRows) {
		return ports.CommunityChannels{}, false, nil
	}
	if err != nil {
		return ports.CommunityChannels{}, false, err
	}
	out.AI = aiFromSettings(settings)

	rows, err := br.Query()
	if err != nil {
		return ports.CommunityChannels{}, false, err
	}
	defer rows.Close()
	for rows.Next() {
		var c ports.ChannelRef
		if err := rows.Scan(&c.ID, &c.State, &c.CategoryID); err != nil {
			return ports.CommunityChannels{}, false, err
		}
		out.Channels = append(out.Channels, c)
	}
	return out, true, rows.Err()
}
