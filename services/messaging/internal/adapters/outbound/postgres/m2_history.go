package postgres

import (
	"context"
	"sort"
	"strings"

	"github.com/devcldkai229/glitch/services/messaging/internal/ports"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// qualifiedMessageCols prefixes every messageSelectCols column with alias.
func qualifiedMessageCols(alias string) string {
	parts := strings.Split(messageSelectCols, ",")
	for i, p := range parts {
		parts[i] = alias + "." + strings.TrimSpace(p)
	}
	return strings.Join(parts, ", ")
}

// ListAroundSQL (#4): two bounded range scans of uq_messages_channel_seq, one
// backward from the anchor (inclusive), one forward, glued by UNION ALL — no
// Sort node, ≤ older+newer+2 index entries read. Main timeline only (§5.3).
var ListAroundSQL = `
	(SELECT ` + messageSelectCols + `
	   FROM messaging.messages
	  WHERE channel_id = $1 AND channel_seq <= $2 AND thread_root_message_id IS NULL
	  ORDER BY channel_seq DESC
	  LIMIT $3)
	UNION ALL
	(SELECT ` + messageSelectCols + `
	   FROM messaging.messages
	  WHERE channel_id = $1 AND channel_seq > $2 AND thread_root_message_id IS NULL
	  ORDER BY channel_seq ASC
	  LIMIT $4)`

// ListAround implements ports.AroundReader. One extra row per side is fetched
// to report has_more without a COUNT.
func (r *MessageRepo) ListAround(ctx context.Context, channelID uuid.UUID, seq int64, older, newer int) (ports.AroundPage, error) {
	rows, err := r.pool.Query(ctx, ListAroundSQL, channelID, seq, older+1, newer+1)
	if err != nil {
		return ports.AroundPage{}, err
	}
	defer rows.Close()
	msgs, err := collectMessages(rows)
	if err != nil {
		return ports.AroundPage{}, err
	}
	// ≤ 52 rows: ordering in Go keeps the SQL plan free of Sort.
	sort.Slice(msgs, func(i, j int) bool { return msgs[i].ChannelSeq > msgs[j].ChannelSeq })
	var page ports.AroundPage
	split := sort.Search(len(msgs), func(i int) bool { return msgs[i].ChannelSeq <= seq })
	newerPart, olderPart := msgs[:split], msgs[split:]
	if len(newerPart) > newer {
		page.HasMoreAfter = true
		newerPart = newerPart[len(newerPart)-newer:]
	}
	if len(olderPart) > older {
		page.HasMoreBefore = true
		olderPart = olderPart[:older]
	}
	page.Messages = append(append(newerPart[:0:0], newerPart...), olderPart...)
	return page, nil
}

var _ ports.AroundReader = (*MessageRepo)(nil)

// Revisions (#8): a PK gate (ACTIVE message of this channel) and a backward
// range scan of uq_message_revisions_message_revision, one batch.
const (
	RevisionGateSQL = `
		SELECT EXISTS (SELECT 1 FROM messaging.messages WHERE id = $1 AND channel_id = $2 AND status = 'ACTIVE')`
	ListRevisionsSQL = `
		SELECT revision, editor_user_id, previous_body, new_body, edited_at
		FROM messaging.message_revisions
		WHERE message_id = $1 AND revision < $2
		ORDER BY revision DESC
		LIMIT $3`
)

// RevisionRepo implements ports.RevisionRepository.
type RevisionRepo struct{ pool *pgxpool.Pool }

// NewRevisionRepo constructs a RevisionRepo.
func NewRevisionRepo(pool *pgxpool.Pool) *RevisionRepo { return &RevisionRepo{pool: pool} }

var _ ports.RevisionRepository = (*RevisionRepo)(nil)

// ListRevisions implements ports.RevisionRepository.
func (r *RevisionRepo) ListRevisions(ctx context.Context, channelID, messageID uuid.UUID, before int32, limit int) (bool, []ports.Revision, error) {
	batch := &pgx.Batch{}
	batch.Queue(RevisionGateSQL, messageID, channelID)
	batch.Queue(ListRevisionsSQL, messageID, before, limit)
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
	out := []ports.Revision{}
	for rows.Next() {
		var v ports.Revision
		if err := rows.Scan(&v.Revision, &v.EditorUserID, &v.PreviousBody, &v.NewBody, &v.EditedAt); err != nil {
			return false, nil, err
		}
		out = append(out, v)
	}
	return true, out, rows.Err()
}
