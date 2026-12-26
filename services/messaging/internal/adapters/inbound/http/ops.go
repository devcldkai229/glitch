package httpapi

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/devcldkai229/glitch/libs/go/platform/opskit"
	"github.com/devcldkai229/glitch/services/messaging/internal/domain/message"
	"github.com/devcldkai229/glitch/services/messaging/internal/ports"
)

// OpsMessages is the moderator delete the operator's removal reuses.
type OpsMessages interface {
	Delete(ctx context.Context, channelID, messageID, actorID uuid.UUID, asModerator bool, outboxID uuid.UUID, now time.Time) (message.Message, error)
}

const opsReportCols = `r.id, r.community_id, r.channel_id, r.message_id, r.reporter_id, r.reason, r.state, r.resolved_at, r.created_at,
	r.source, r.ai_category, r.ai_confidence, r.appealed_at`

// ReportResolver closes every open report of a message inside tx.
type ReportResolver func(ctx context.Context, tx pgx.Tx, messageID uuid.UUID, state string, by uuid.UUID, now time.Time) (int64, error)

// RegisterOps mounts /ops/v1 (contracts/ops/trust-safety-ops.md). The list
// never shows content; the evidence of one report does, and is audited.
func RegisterOps(mux *http.ServeMux, k *opskit.Kit, msgs OpsMessages, resolve ReportResolver) {
	k.Read(mux, "GET /ops/v1/reports", "messaging.report.read", func(ctx context.Context, r *opskit.Request) (any, error) {
		q := r.URL.Query()
		cur, err := r.Cursor()
		if err != nil {
			return nil, err
		}
		var community *uuid.UUID
		if v := q.Get("community_id"); v != "" {
			id, err := uuid.Parse(v)
			if err != nil {
				return nil, opskit.ErrInvalid
			}
			community = &id
		}
		state := q.Get("state")
		if state == "" {
			state = "OPEN"
		}
		limit := r.Limit(50, 100)
		items, err := opskit.Rows(ctx, k.Pool, `SELECT `+opsReportCols+`, e.author_user_id,
				(SELECT count(*) FROM messaging.message_reports x WHERE x.message_id = r.message_id) AS reports
			FROM messaging.message_reports r LEFT JOIN messaging.report_evidence e ON e.message_id = r.message_id
			WHERE r.state = $1 AND ($2::uuid IS NULL OR r.community_id = $2) AND ($3 = '' OR r.reason = $3)
			  AND ($4::uuid IS NULL OR r.id < $4) ORDER BY r.id DESC LIMIT $5`, state, community, q.Get("reason"), cur, limit)
		return opskit.Page(items, limit), err
	})
	k.AuditedRead(mux, "GET /ops/v1/reports/{id}", "messaging.report.read", "report", "id", func(ctx context.Context, r *opskit.Request) (any, error) {
		id, err := r.ID("id")
		if err != nil {
			return nil, err
		}
		rep, err := opskit.Row(ctx, k.Pool, `SELECT `+opsReportCols+`, r.note FROM messaging.message_reports r WHERE r.id = $1`, id)
		if err != nil {
			return nil, err
		}
		ev, err := opskit.Rows(ctx, k.Pool, `SELECT e.author_user_id, e.body_text, e.attachments, e.message_at, e.captured_at,
				coalesce(m.status, 'GONE') AS message_status
			FROM messaging.report_evidence e LEFT JOIN messaging.messages m ON m.id = e.message_id WHERE e.message_id = $1`, rep["message_id"])
		if err != nil {
			return nil, err
		}
		others, err := opskit.Rows(ctx, k.Pool, `SELECT id, reporter_id, reason, note, state, created_at FROM messaging.message_reports
			WHERE message_id = $1 ORDER BY created_at LIMIT 100`, rep["message_id"])
		if err != nil {
			return nil, err
		}
		out := map[string]any{"report": rep, "evidence": nil, "reports": others}
		if len(ev) > 0 {
			out["evidence"] = ev[0]
		}
		return out, nil
	})
	k.Write(mux, "POST /ops/v1/reports/{id}/resolve", opskit.Op{Perm: "messaging.report.resolve", TargetType: "report", TargetPath: "id",
		Tx: func(ctx context.Context, tx pgx.Tx, r *opskit.Request) (opskit.Result, error) {
			id, err := r.ID("id")
			if err != nil {
				return opskit.Result{}, err
			}
			var b struct {
				State string `json:"state"`
			}
			if err := r.Decode(&b); err != nil {
				return opskit.Result{}, err
			}
			if b.State != "DISMISSED" && b.State != "ACTIONED" {
				return opskit.Result{}, opskit.ErrInvalid
			}
			// A decision closes every open report of the message.
			// Dismissing it shows a message hidden by AI moderation again.
			var messageID uuid.UUID
			if err := tx.QueryRow(ctx, `SELECT message_id FROM messaging.message_reports WHERE id = $1`, id).Scan(&messageID); err != nil {
				return opskit.Result{}, err // no rows → 404
			}
			closed, err := resolve(ctx, tx, messageID, b.State, r.P.Claims.StaffID, time.Now().UTC())
			if err != nil {
				return opskit.Result{}, err
			}
			if closed == 0 {
				return opskit.Result{}, opskit.ErrConflict
			}
			return opskit.Result{Body: map[string]any{"closed": closed, "state": b.State},
				Details: map[string]any{"state": b.State, "closed": closed}}, nil
		}})
	k.Write(mux, "POST /ops/v1/messages/{id}/remove", opskit.Op{Perm: "messaging.message.remove", TargetType: "message", TargetPath: "id",
		Run: func(ctx context.Context, r *opskit.Request) (opskit.Result, error) {
			id, err := r.ID("id")
			if err != nil {
				return opskit.Result{}, err
			}
			// Community messages only: no operator reaches a direct message here.
			var channel, community uuid.UUID
			err = k.Pool.QueryRow(ctx, `SELECT channel_id, community_id FROM messaging.messages
				WHERE id = $1 AND community_id IS NOT NULL AND direct_conversation_id IS NULL`, id).Scan(&channel, &community)
			if err != nil {
				return opskit.Result{}, err // no rows → 404
			}
			if _, err := msgs.Delete(ctx, channel, id, r.P.Claims.StaffID, true, uuid.Must(uuid.NewV7()), time.Now().UTC()); err != nil {
				if errors.Is(err, ports.ErrNotFound) {
					return opskit.Result{}, opskit.ErrNotFound
				}
				return opskit.Result{}, err
			}
			err = pgx.BeginFunc(ctx, k.Pool, func(tx pgx.Tx) error {
				_, err := resolve(ctx, tx, id, "ACTIONED", r.P.Claims.StaffID, time.Now().UTC())
				return err
			})
			return opskit.Result{Body: map[string]any{"id": id, "status": "DELETED"},
				Details: map[string]any{"channel_id": channel, "community_id": community}}, err
		}})
}
