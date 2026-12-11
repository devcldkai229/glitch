package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/devcldkai229/glitch/services/messaging/internal/ports"
)

// ReportRepo owns messaging.message_reports (GL-ADR-056).
type ReportRepo struct{ pool *pgxpool.Pool }

// NewReportRepo wires the report repository.
func NewReportRepo(pool *pgxpool.Pool) *ReportRepo { return &ReportRepo{pool: pool} }

var _ ports.ReportRepository = (*ReportRepo)(nil)

const reportCols = `id, community_id, channel_id, message_id, reporter_id, reason, note, state, resolved_by, resolved_at, created_at`

func scanReport(row pgx.Row) (ports.Report, error) {
	var r ports.Report
	err := row.Scan(&r.ID, &r.CommunityID, &r.ChannelID, &r.MessageID, &r.ReporterID, &r.Reason, &r.Note, &r.State,
		&r.ResolvedBy, &r.ResolvedAt, &r.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return r, ErrNotFound
	}
	return r, err
}

// CreateReportSQL inserts once per (message, reporter); a repeat returns the
// existing row (created=false) without touching it.
const CreateReportSQL = `
	WITH ins AS (
	    INSERT INTO messaging.message_reports (id, community_id, channel_id, message_id, reporter_id, reason, note, created_at, updated_at)
	    VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $8)
	    ON CONFLICT (message_id, reporter_id) DO NOTHING
	    RETURNING ` + reportCols + `, true AS created
	), evidence AS (
	    -- What the message said when it was first reported (GL-ADR-068).
	    INSERT INTO messaging.report_evidence (message_id, community_id, channel_id, author_user_id, body_text, attachments, message_at)
	    SELECT m.id, $2, m.channel_id, m.author_user_id, m.body_text,
	           coalesce((SELECT jsonb_agg(jsonb_build_object('asset_id', a.asset_id, 'filename', a.filename_snapshot, 'mime', a.mime_snapshot) ORDER BY a.position)
	                     FROM messaging.message_attachments a WHERE a.message_id = m.id), '[]'::jsonb), m.created_at
	      FROM messaging.messages m WHERE m.id = $4 AND EXISTS (SELECT 1 FROM ins)
	    ON CONFLICT (message_id) DO NOTHING
	)
	SELECT * FROM ins
	UNION ALL
	SELECT ` + reportCols + `, false FROM messaging.message_reports
	 WHERE message_id = $4 AND reporter_id = $5 AND NOT EXISTS (SELECT 1 FROM ins)`

// Create implements ports.ReportRepository.
func (r *ReportRepo) Create(ctx context.Context, in ports.Report) (ports.Report, bool, error) {
	var out ports.Report
	var created bool
	err := r.pool.QueryRow(ctx, CreateReportSQL, in.ID, in.CommunityID, in.ChannelID, in.MessageID, in.ReporterID,
		in.Reason, in.Note, in.CreatedAt).Scan(&out.ID, &out.CommunityID, &out.ChannelID, &out.MessageID, &out.ReporterID,
		&out.Reason, &out.Note, &out.State, &out.ResolvedBy, &out.ResolvedAt, &out.CreatedAt, &created)
	return out, created, err
}

// Get implements ports.ReportRepository.
func (r *ReportRepo) Get(ctx context.Context, id uuid.UUID) (ports.Report, error) {
	return scanReport(r.pool.QueryRow(ctx, `SELECT `+reportCols+` FROM messaging.message_reports WHERE id = $1`, id))
}

// QueueChannels implements ports.ReportRepository (index-only on idx_message_reports_queue).
func (r *ReportRepo) QueueChannels(ctx context.Context, communityID uuid.UUID, state string) ([]uuid.UUID, error) {
	rows, err := r.pool.Query(ctx, `SELECT DISTINCT channel_id FROM messaging.message_reports WHERE community_id = $1 AND state = $2`, communityID, state)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
}

// QueueSQL groups the reports of each message: the newest report is the
// item (and the keyset), with the open count and the distinct reasons.
const QueueSQL = `
	WITH r AS (
	    SELECT ` + reportCols + `
	      FROM messaging.message_reports
	     WHERE community_id = $1 AND state = $2 AND channel_id = ANY($3)
	), latest AS (
	    SELECT DISTINCT ON (message_id) * FROM r ORDER BY message_id, created_at DESC, id DESC
	)
	SELECT l.id, l.community_id, l.channel_id, l.message_id, l.reporter_id, l.reason, l.note, l.state, l.resolved_by,
	       l.resolved_at, l.created_at,
	       (SELECT count(*) FROM r WHERE r.message_id = l.message_id),
	       (SELECT array_agg(DISTINCT r.reason ORDER BY r.reason) FROM r WHERE r.message_id = l.message_id)
	  FROM latest l
	 WHERE (l.created_at, l.id) < ($4, $5)
	 ORDER BY l.created_at DESC, l.id DESC
	 LIMIT $6`

// Queue implements ports.ReportRepository.
func (r *ReportRepo) Queue(ctx context.Context, communityID uuid.UUID, state string, channels []uuid.UUID, beforeAt time.Time, beforeID uuid.UUID, limit int) ([]ports.ReportQueueItem, error) {
	rows, err := r.pool.Query(ctx, QueueSQL, communityID, state, channels, beforeAt, beforeID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ports.ReportQueueItem
	for rows.Next() {
		var it ports.ReportQueueItem
		x := &it.Report
		if err := rows.Scan(&x.ID, &x.CommunityID, &x.ChannelID, &x.MessageID, &x.ReporterID, &x.Reason, &x.Note, &x.State,
			&x.ResolvedBy, &x.ResolvedAt, &x.CreatedAt, &it.Reports, &it.Reasons); err != nil {
			return nil, err
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

// Resolve implements ports.ReportRepository.
func (r *ReportRepo) Resolve(ctx context.Context, messageID uuid.UUID, state string, by uuid.UUID, now time.Time) (int64, error) {
	tag, err := r.pool.Exec(ctx, `
		UPDATE messaging.message_reports
		   SET state = $2, resolved_by = $3, resolved_at = $4, updated_at = $4, version = version + 1
		 WHERE message_id = $1 AND state = 'OPEN'`, messageID, state, by, now)
	return tag.RowsAffected(), err
}
