package opskit

import (
	"context"
	"net/http"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/devcldkai229/glitch/libs/go/platform/opsauth"
)

// Gone answers 410 use_ops_api: the operator route moved to /ops/v1.
func Gone() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		opsauth.WriteError(w, http.StatusGone, "use_ops_api", "this operator route moved to /ops/v1")
	})
}

// DeadLetters mounts the list and the replay of <schema>.outbox_events rows
// that gave up, under <domain>.deadletter.read and .replay. Payloads are
// never shown.
func (k *Kit) DeadLetters(mux *http.ServeMux, domain string) {
	k.Read(mux, "GET /ops/v1/dead-letters", domain+".deadletter.read", func(ctx context.Context, r *Request) (any, error) {
		items, err := Rows(ctx, k.Pool, `SELECT event_id, event_type, attempts, created_at FROM `+k.Schema+`.outbox_events
			WHERE published_at IS NULL AND failure_code = 'dead_letter' ORDER BY created_at LIMIT $1`, r.Limit(50, 100))
		return map[string]any{"items": items}, err
	})
	k.Write(mux, "POST /ops/v1/dead-letters/replay", Op{Perm: domain + ".deadletter.replay", TargetType: "dead_letters",
		Tx: func(ctx context.Context, tx pgx.Tx, r *Request) (Result, error) {
			var b struct {
				EventIDs []uuid.UUID `json:"event_ids"`
			}
			if err := r.Decode(&b); err != nil {
				return Result{}, err
			}
			if len(b.EventIDs) == 0 || len(b.EventIDs) > 500 {
				return Result{}, Errorf(http.StatusBadRequest, "invalid_input", "event_ids: 1..500 ids")
			}
			tag, err := tx.Exec(ctx, `UPDATE `+k.Schema+`.outbox_events SET attempts = 0, failure_code = NULL, next_attempt_at = now()
				WHERE event_id = ANY($1) AND published_at IS NULL AND failure_code = 'dead_letter'`, b.EventIDs)
			n := tag.RowsAffected()
			return Result{Body: map[string]any{"replayed": n},
				Details: map[string]any{"replayed": n, "event_ids": b.EventIDs[:min(len(b.EventIDs), 50)]}}, err
		}})
}

// Wrap puts the ops routes in front of app: /ops/v1 and the internal
// reconciler lookup are the kit's, everything else is app's.
func (k *Kit) Wrap(app http.Handler, mount func(mux *http.ServeMux, k *Kit)) http.Handler {
	mux := http.NewServeMux()
	mux.Handle("/", app)
	k.MountCommon(mux)
	if mount != nil {
		mount(mux, k)
	}
	return mux
}

// AuditedRead mounts a sensitive T0 route: every successful read leaves an
// audit row, and a read that cannot be recorded is not answered.
func (k *Kit) AuditedRead(mux *http.ServeMux, pattern, perm, targetType, pathName string, fn func(ctx context.Context, r *Request) (any, error)) {
	k.Read(mux, pattern, perm, func(ctx context.Context, r *Request) (any, error) {
		out, err := fn(ctx, r)
		if err != nil {
			return nil, err
		}
		return out, k.entry(r.P, perm, targetType, r.PathValue(pathName)).insert(ctx, poolExec(k.Pool))
	})
}

// OutboxQueue is the QueueSQL of a service with a standard outbox.
func OutboxQueue(schema string) string {
	if !schemaRe.MatchString(schema) {
		panic("opskit: bad schema " + schema)
	}
	return `SELECT 'outbox' AS name, count(*) FILTER (WHERE failure_code IS DISTINCT FROM 'dead_letter') AS pending,
		coalesce(extract(epoch FROM now() - min(created_at) FILTER (WHERE failure_code IS DISTINCT FROM 'dead_letter')), 0)::double precision AS oldest_seconds,
		count(*) FILTER (WHERE failure_code = 'dead_letter') AS dead
		FROM ` + schema + `.outbox_events WHERE published_at IS NULL`
}
