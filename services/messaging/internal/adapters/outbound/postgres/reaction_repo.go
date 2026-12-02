package postgres

import (
	"context"

	"github.com/devcldkai229/glitch/services/messaging/internal/ports"
	"github.com/jackc/pgx/v5/pgxpool"
)

// AddReactionSQL is #9 as ONE statement (1 RTT, atomic, row locks always taken in
// the order reaction row → count row, same as remove, so add/remove cannot deadlock):
//   - m:   message PK probe scoped to the channel (IDOR guard), ACTIVE only;
//   - cap: distinct-key cap on uq_message_reaction_counts_message_emoji prefix. An
//     existing key is always allowed. Soft under concurrency (documented; ≤ few over);
//   - r:   upsert on uq_message_reactions_message_user_emoji; re-activates only when
//     inactive, so a repeated PUT returns no row and never double counts;
//   - c:   count +1 on the same unique key (HOT: count is not indexed, fillfactor 70);
//   - ob/n: reaction.changed outbox (rt:ch) + NOTIFY only when something changed.
const AddReactionSQL = `
WITH m AS (
    SELECT id FROM messaging.messages WHERE id = $1 AND channel_id = $2 AND status = 'ACTIVE'
), cap AS (
    SELECT EXISTS (SELECT 1 FROM messaging.message_reaction_counts
                   WHERE message_id = $1 AND emoji_key = $4 AND count > 0)
        OR (SELECT count(*) FROM messaging.message_reaction_counts
            WHERE message_id = $1 AND count > 0) < $8 AS ok
), r AS (
    INSERT INTO messaging.message_reactions (id, message_id, user_id, emoji_key, active, reacted_at, created_at, updated_at)
    SELECT $5, m.id, $3, $4, true, $7, $7, $7 FROM m, cap WHERE cap.ok
    ON CONFLICT (message_id, user_id, emoji_key) DO UPDATE
       SET active = true, reacted_at = EXCLUDED.reacted_at, removed_at = NULL,
           updated_at = EXCLUDED.reacted_at, version = messaging.message_reactions.version + 1
     WHERE NOT messaging.message_reactions.active
    RETURNING message_id
), c AS (
    INSERT INTO messaging.message_reaction_counts (id, message_id, emoji_key, count, created_at, updated_at)
    SELECT $6, r.message_id, $4, 1, $7, $7 FROM r
    ON CONFLICT (message_id, emoji_key) DO UPDATE
       SET count = messaging.message_reaction_counts.count + 1, updated_at = EXCLUDED.updated_at,
           version = messaging.message_reaction_counts.version + 1
    RETURNING count
), ob AS (
    INSERT INTO messaging.outbox_events (event_id, aggregate_type, aggregate_id, event_type,
        schema_version, occurred_at, created_at, payload, next_attempt_at, traceparent)
    SELECT $9, 'message', $1, 'reaction.changed', 1, $7, $7,
           jsonb_build_object('message_id', $1::uuid, 'channel_id', $2::uuid, 'emoji', $4::text,
                              'count', c.count, 'actor_id', $3::uuid, 'op', 'add'),
           $7, $10::text
    FROM c
    RETURNING 1
), n AS (
    SELECT pg_notify('messaging_outbox', '') FROM ob
)
SELECT EXISTS (SELECT 1 FROM m), COALESCE((SELECT ok FROM cap), false),
       (SELECT count FROM c), (SELECT count(*) FROM n)`

// RemoveReactionSQL is #10 as ONE statement, symmetric to AddReactionSQL.
// The message may be deleted (a user can always take back a reaction) but must
// belong to the channel. chk_message_reaction_counts_count (count >= 0) guards c.
const RemoveReactionSQL = `
WITH m AS (
    SELECT id FROM messaging.messages WHERE id = $1 AND channel_id = $2
), r AS (
    UPDATE messaging.message_reactions
       SET active = false, removed_at = $5, updated_at = $5, version = version + 1
     WHERE message_id = (SELECT id FROM m) AND user_id = $3 AND emoji_key = $4 AND active
    RETURNING message_id
), c AS (
    UPDATE messaging.message_reaction_counts
       SET count = count - 1, updated_at = $5, version = version + 1
     WHERE message_id = $1 AND emoji_key = $4 AND EXISTS (SELECT 1 FROM r)
    RETURNING count
), ob AS (
    INSERT INTO messaging.outbox_events (event_id, aggregate_type, aggregate_id, event_type,
        schema_version, occurred_at, created_at, payload, next_attempt_at, traceparent)
    SELECT $6, 'message', $1, 'reaction.changed', 1, $5, $5,
           jsonb_build_object('message_id', $1::uuid, 'channel_id', $2::uuid, 'emoji', $4::text,
                              'count', c.count, 'actor_id', $3::uuid, 'op', 'remove'),
           $5, $7::text
    FROM c
    RETURNING 1
), n AS (
    SELECT pg_notify('messaging_outbox', '') FROM ob
)
SELECT EXISTS (SELECT 1 FROM m), (SELECT count FROM c), (SELECT count(*) FROM n)`

// ReactionRepo implements ports.ReactionRepository.
type ReactionRepo struct {
	pool *pgxpool.Pool
}

// NewReactionRepo constructs a ReactionRepo.
func NewReactionRepo(pool *pgxpool.Pool) *ReactionRepo { return &ReactionRepo{pool: pool} }

var _ ports.ReactionRepository = (*ReactionRepo)(nil)

// AddReaction implements ports.ReactionRepository.
func (r *ReactionRepo) AddReaction(ctx context.Context, in ports.ReactionInput) (ports.ReactionOutcome, error) {
	var out ports.ReactionOutcome
	var capOK bool
	var count *int64
	var notified int64
	err := r.pool.QueryRow(ctx, AddReactionSQL,
		in.MessageID, in.ChannelID, in.UserID, in.Key, in.ReactionID, in.CountID, in.Now, in.MaxDistinct, in.OutboxEventID, traceOf(ctx),
	).Scan(&out.MessageFound, &capOK, &count, &notified)
	if err != nil {
		return ports.ReactionOutcome{}, err
	}
	out.LimitReached = out.MessageFound && !capOK
	if count != nil {
		out.Changed, out.Count = true, *count
	}
	return out, nil
}

// RemoveReaction implements ports.ReactionRepository.
func (r *ReactionRepo) RemoveReaction(ctx context.Context, in ports.ReactionInput) (ports.ReactionOutcome, error) {
	var out ports.ReactionOutcome
	var count *int64
	var notified int64
	err := r.pool.QueryRow(ctx, RemoveReactionSQL,
		in.MessageID, in.ChannelID, in.UserID, in.Key, in.Now, in.OutboxEventID, traceOf(ctx),
	).Scan(&out.MessageFound, &count, &notified)
	if err != nil {
		return ports.ReactionOutcome{}, err
	}
	if count != nil {
		out.Changed, out.Count = true, *count
	}
	return out, nil
}
