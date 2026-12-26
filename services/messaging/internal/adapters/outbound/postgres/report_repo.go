package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/devcldkai229/glitch/services/messaging/internal/domain/message"
	"github.com/devcldkai229/glitch/services/messaging/internal/ports"
)

// ReportRepo owns messaging.message_reports (GL-ADR-056).
type ReportRepo struct{ pool *pgxpool.Pool }

// NewReportRepo wires the report repository.
func NewReportRepo(pool *pgxpool.Pool) *ReportRepo { return &ReportRepo{pool: pool} }

var _ ports.ReportRepository = (*ReportRepo)(nil)

const reportCols = `id, community_id, channel_id, message_id, reporter_id, reason, note, state, resolved_by, resolved_at, created_at,
	ai_category, ai_confidence, appeal_note, appealed_at`

// reportRow scans reportCols; done moves the AI columns into the report.
type reportRow struct {
	r          ports.Report
	category   *string
	confidence *float32
	appeal     *string
	appealedAt *time.Time
}

func (x *reportRow) dest(more ...any) []any {
	return append([]any{&x.r.ID, &x.r.CommunityID, &x.r.ChannelID, &x.r.MessageID, &x.r.ReporterID, &x.r.Reason, &x.r.Note, &x.r.State,
		&x.r.ResolvedBy, &x.r.ResolvedAt, &x.r.CreatedAt, &x.category, &x.confidence, &x.appeal, &x.appealedAt}, more...)
}

func (x *reportRow) done() ports.Report {
	x.r.AI = finding(x.category, x.confidence, x.appeal, x.appealedAt)
	return x.r
}

func finding(category *string, confidence *float32, appeal *string, appealedAt *time.Time) *ports.AIFinding {
	if category == nil {
		return nil
	}
	return &ports.AIFinding{Category: *category, Confidence: confidence, AppealNote: appeal, AppealedAt: appealedAt}
}

func scanReport(row pgx.Row) (ports.Report, error) {
	var x reportRow
	err := row.Scan(x.dest()...)
	if errors.Is(err, pgx.ErrNoRows) {
		return x.r, ErrNotFound
	}
	return x.done(), err
}

// reportEvidenceSQL: what the message said when it was first reported (GL-ADR-068).
const reportEvidenceSQL = `
	    INSERT INTO messaging.report_evidence (message_id, community_id, channel_id, author_user_id, body_text, attachments, message_at)
	    SELECT m.id, m.community_id, m.channel_id, m.author_user_id, m.body_text,
	           coalesce((SELECT jsonb_agg(jsonb_build_object('asset_id', a.asset_id, 'filename', a.filename_snapshot, 'mime', a.mime_snapshot) ORDER BY a.position)
	                     FROM messaging.message_attachments a WHERE a.message_id = m.id), '[]'::jsonb), m.created_at
	      FROM messaging.messages m`

// CreateReportSQL inserts once per (message, reporter); a repeat returns the
// existing row (created=false) without touching it.
const CreateReportSQL = `
	WITH ins AS (
	    INSERT INTO messaging.message_reports (id, community_id, channel_id, message_id, reporter_id, reason, note, created_at, updated_at)
	    VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $8)
	    ON CONFLICT (message_id, reporter_id) DO NOTHING
	    RETURNING ` + reportCols + `, true AS created
	), evidence AS (` + reportEvidenceSQL + `
	     WHERE m.id = $4 AND EXISTS (SELECT 1 FROM ins)
	    ON CONFLICT (message_id) DO NOTHING
	)
	SELECT * FROM ins
	UNION ALL
	SELECT ` + reportCols + `, false FROM messaging.message_reports
	 WHERE message_id = $4 AND reporter_id = $5 AND NOT EXISTS (SELECT 1 FROM ins)`

// Create implements ports.ReportRepository.
func (r *ReportRepo) Create(ctx context.Context, in ports.Report) (ports.Report, bool, error) {
	var out reportRow
	var created bool
	err := r.pool.QueryRow(ctx, CreateReportSQL, in.ID, in.CommunityID, in.ChannelID, in.MessageID, in.ReporterID,
		in.Reason, in.Note, in.CreatedAt).Scan(out.dest(&created)...)
	return out.done(), created, err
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
	       l.resolved_at, l.created_at, l.ai_category, l.ai_confidence, l.appeal_note, l.appealed_at,
	       (SELECT count(*) FROM r WHERE r.message_id = l.message_id),
	       (SELECT array_agg(DISTINCT r.reason ORDER BY r.reason) FROM r WHERE r.message_id = l.message_id),
	       ai.ai_category, ai.ai_confidence, ai.appeal_note, ai.appealed_at
	  FROM latest l LEFT JOIN r ai ON ai.message_id = l.message_id AND ai.ai_category IS NOT NULL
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
		var x, ai reportRow
		if err := rows.Scan(x.dest(&it.Reports, &it.Reasons, &ai.category, &ai.confidence, &ai.appeal, &ai.appealedAt)...); err != nil {
			return nil, err
		}
		it.Report, it.AI = x.done(), ai.done().AI
		out = append(out, it)
	}
	return out, rows.Err()
}

// moderatedEventSQL announces a change of moderation_state (ids and state
// only, never the text): open clients refetch, Search rebuilds the window.
const moderatedEventSQL = `
	    INSERT INTO messaging.outbox_events (event_id, aggregate_type, aggregate_id, aggregate_version,
	        event_type, schema_version, occurred_at, created_at, payload, next_attempt_at, traceparent)
	    SELECT gen_random_uuid(), 'message', upd.id, upd.version, 'message.moderated', 1, $4, $4,
	           jsonb_build_object('id', upd.id, 'channel_id', upd.channel_id, 'community_id', upd.community_id,
	               'seq', upd.channel_seq, 'author_id', upd.author_user_id, 'content_revision', upd.content_revision,
	               'moderation_state', upd.moderation_state,
	               'thread_id', (SELECT t.id FROM messaging.threads t WHERE t.root_message_id = upd.thread_root_message_id)),
	           $4, $5::text
	    FROM upd
	    RETURNING 1`

// ModerateSQL files the AI finding of one content revision and hides the
// message when asked, atomically. The row lock makes it wait for a running
// edit, whose new revision then makes this finding stale. The same revision
// is never filed twice: a moderator who dismissed it is not asked again.
const ModerateSQL = `
	WITH msg AS (
	    SELECT id, community_id, channel_id, author_user_id, status, content_revision
	    FROM messaging.messages WHERE id = $1 AND channel_id = $2 AND community_id IS NOT NULL
	    FOR NO KEY UPDATE
	), rep AS (
	    INSERT INTO messaging.message_reports AS r (id, community_id, channel_id, message_id, reporter_id, reason, note,
	        source, ai_category, ai_confidence, content_revision, created_at, updated_at)
	    SELECT $6, msg.community_id, msg.channel_id, msg.id, $7, $8, $9, 'AI', $10, $11, msg.content_revision, $4, $4
	    FROM msg WHERE msg.status = 'ACTIVE' AND msg.content_revision = $3
	    ON CONFLICT (message_id, reporter_id) DO UPDATE
	        SET reason = EXCLUDED.reason, note = EXCLUDED.note, ai_category = EXCLUDED.ai_category,
	            ai_confidence = EXCLUDED.ai_confidence, content_revision = EXCLUDED.content_revision, state = 'OPEN',
	            resolved_by = NULL, resolved_at = NULL, appeal_note = NULL, appealed_at = NULL,
	            created_at = EXCLUDED.created_at, updated_at = EXCLUDED.updated_at, version = r.version + 1
	      WHERE r.content_revision < EXCLUDED.content_revision
	    RETURNING r.message_id
	), evidence AS (` + reportEvidenceSQL + `
	     WHERE m.id = $1 AND EXISTS (SELECT 1 FROM rep)
	    ON CONFLICT (message_id) DO NOTHING
	), upd AS (
	    UPDATE messaging.messages m SET moderation_state = 'RESTRICTED', version = m.version + 1, updated_at = $4
	      FROM rep WHERE m.id = rep.message_id AND $12 AND m.moderation_state = 'VISIBLE'
	    RETURNING m.*
	), ob AS (` + moderatedEventSQL + `
	), n AS (
	    SELECT pg_notify('messaging_outbox', '') FROM ob
	)
	SELECT msg.content_revision <> $3, (SELECT count(*) FROM rep) > 0, (SELECT count(*) FROM upd) > 0, (SELECT count(*) FROM n)
	FROM msg`

// Moderate implements ports.ReportRepository.
func (r *ReportRepo) Moderate(ctx context.Context, in ports.ModerationInput) (ports.ModerationOutcome, error) {
	var out ports.ModerationOutcome
	var notified int64
	err := r.pool.QueryRow(ctx, ModerateSQL, in.MessageID, in.ChannelID, in.ContentRevision, in.Now, traceOf(ctx), in.ReportID,
		message.AutoModUserID, in.Reason, in.Note, in.Category, in.Confidence, in.Hide).Scan(&out.Stale, &out.Filed, &out.Hidden, &notified)
	if errors.Is(err, pgx.ErrNoRows) {
		return out, ErrNotFound
	}
	return out, err
}

// Appeal implements ports.ReportRepository. A hidden message always has its
// open AI report: dismissing the report shows the message, deleting tombstones it.
func (r *ReportRepo) Appeal(ctx context.Context, channelID, messageID, authorID uuid.UUID, note *string, now time.Time) (bool, error) {
	tag, err := r.pool.Exec(ctx, `
		UPDATE messaging.message_reports r
		   SET appeal_note = CASE WHEN r.appealed_at IS NULL THEN $4 ELSE r.appeal_note END,
		       appealed_at = coalesce(r.appealed_at, $5), updated_at = $5, version = r.version + 1
		  FROM messaging.messages m
		 WHERE m.id = $1 AND m.channel_id = $2 AND m.author_user_id = $3 AND m.status = 'ACTIVE' AND m.moderation_state = 'RESTRICTED'
		   AND r.message_id = m.id AND r.source = 'AI' AND r.state = 'OPEN'`, messageID, channelID, authorID, note, now)
	return tag.RowsAffected() > 0, err
}

// ResolveReportsSQL closes every open report of a message. Dismissing them
// shows a hidden message again; AI moderation hears how its finding was judged
// (message.report_resolved, sent to the bus and to the deciding user only).
const ResolveReportsSQL = `
	WITH closed AS (
	    UPDATE messaging.message_reports
	       SET state = $2, resolved_by = $3, resolved_at = $4, updated_at = $4, version = version + 1
	     WHERE message_id = $1 AND state = 'OPEN'
	    RETURNING community_id, channel_id, source, content_revision
	), upd AS (
	    UPDATE messaging.messages m SET moderation_state = 'VISIBLE', version = m.version + 1, updated_at = $4
	     WHERE m.id = $1 AND $2 = 'DISMISSED' AND m.status = 'ACTIVE' AND m.moderation_state = 'RESTRICTED'
	       AND EXISTS (SELECT 1 FROM closed)
	    RETURNING m.*
	), ob AS (` + moderatedEventSQL + `
	), verdict AS (
	    INSERT INTO messaging.outbox_events (event_id, aggregate_type, aggregate_id, aggregate_version,
	        event_type, schema_version, occurred_at, created_at, payload, next_attempt_at, traceparent)
	    SELECT gen_random_uuid(), 'message_report', $1, c.content_revision, 'message.report_resolved', 1, $4, $4,
	           jsonb_build_object('id', $1::uuid, 'community_id', c.community_id, 'channel_id', c.channel_id, 'user_id', $3::uuid,
	               'content_revision', c.content_revision, 'state', $2::text), $4, $5::text
	    FROM closed c WHERE c.source = 'AI'
	    RETURNING 1
	), n AS (
	    SELECT pg_notify('messaging_outbox', '') FROM (SELECT 1 FROM ob UNION ALL SELECT 1 FROM verdict) x
	)
	SELECT (SELECT count(*) FROM closed), (SELECT count(*) FROM n)`

// ResolveReportsTx closes the reports inside the caller's transaction (operators).
func ResolveReportsTx(ctx context.Context, tx pgx.Tx, messageID uuid.UUID, state string, by uuid.UUID, now time.Time) (int64, error) {
	return resolveReports(tx.QueryRow(ctx, ResolveReportsSQL, messageID, state, by, now, traceOf(ctx)))
}

func resolveReports(row pgx.Row) (closed int64, err error) {
	var notified int64
	err = row.Scan(&closed, &notified)
	return closed, err
}

// Resolve implements ports.ReportRepository.
func (r *ReportRepo) Resolve(ctx context.Context, messageID uuid.UUID, state string, by uuid.UUID, now time.Time) (int64, error) {
	return resolveReports(r.pool.QueryRow(ctx, ResolveReportsSQL, messageID, state, by, now, traceOf(ctx)))
}
