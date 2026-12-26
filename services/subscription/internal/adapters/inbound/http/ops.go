package httpapi

import (
	"context"
	"errors"
	"net/http"

	"github.com/google/uuid"

	"github.com/devcldkai229/glitch/libs/go/platform/opskit"
	"github.com/devcldkai229/glitch/services/subscription/internal/application/apperrors"
	"github.com/devcldkai229/glitch/services/subscription/internal/application/override"
)

// RegisterOps mounts /ops/v1 (contracts/ops/billing-ops.md).
func RegisterOps(mux *http.ServeMux, k *opskit.Kit, grant *override.Handler) {
	k.Read(mux, "GET /ops/v1/plans", "subscription.billing.read", func(ctx context.Context, _ *opskit.Request) (any, error) {
		items, err := opskit.Rows(ctx, k.Pool, `SELECT code, name, scope, tier_rank, state, billing_period, price_minor, currency::text AS currency
			FROM subscription.plans ORDER BY scope, tier_rank`)
		return map[string]any{"items": items}, err
	})
	k.Read(mux, "GET /ops/v1/billing/{type}/{id}", "subscription.billing.read", func(ctx context.Context, r *opskit.Request) (any, error) {
		id, err := r.ID("id")
		if err != nil {
			return nil, err
		}
		typ := r.PathValue("type")
		if typ != "USER" && typ != "COMMUNITY" {
			return nil, opskit.ErrInvalid
		}
		subs, err := opskit.Rows(ctx, k.Pool, `SELECT s.id, p.code AS plan, s.status, s.started_at, s.current_period_start, s.current_period_end,
				s.cancel_at_period_end, s.trial_end, s.grace_until, s.version
			FROM subscription.subscriptions s JOIN subscription.plan_versions v ON v.id = s.plan_version_id
			JOIN subscription.plans p ON p.id = v.plan_id
			WHERE s.subscriber_type = $1 AND s.subscriber_id = $2 ORDER BY s.started_at DESC LIMIT 20`, typ, id)
		if err != nil {
			return nil, err
		}
		inv, err := opskit.Rows(ctx, k.Pool, `SELECT id, subscription_id, invoice_number, status, total_minor, currency::text AS currency,
				issued_at, due_at, paid_at
			FROM subscription.invoices WHERE subscriber_type = $1 AND subscriber_id = $2 ORDER BY created_at DESC LIMIT 50`, typ, id)
		if err != nil {
			return nil, err
		}
		ent, err := opskit.Rows(ctx, k.Pool, `SELECT feature_key, allowed, hard_limit, expires_at FROM subscription.entitlement_snapshots
			WHERE subscriber_type = $1 AND subscriber_id = $2 ORDER BY feature_key`, typ, id)
		return map[string]any{"subscriptions": subs, "invoices": inv, "entitlements": ent}, err
	})
	k.Read(mux, "GET /ops/v1/invoices", "subscription.billing.read", func(ctx context.Context, r *opskit.Request) (any, error) {
		cur, err := r.Cursor()
		if err != nil {
			return nil, err
		}
		limit := r.Limit(50, 100)
		items, err := opskit.Rows(ctx, k.Pool, `SELECT id, subscriber_type, subscriber_id, invoice_number, status, total_minor,
				currency::text AS currency, issued_at, due_at, paid_at FROM subscription.invoices
			WHERE ($1 = '' OR status = $1) AND ($2::uuid IS NULL OR id < $2) ORDER BY id DESC LIMIT $3`,
			r.URL.Query().Get("status"), cur, limit)
		return opskit.Page(items, limit), err
	})

	type body struct {
		SubscriberType string `json:"subscriber_type"`
		PlanCode       string `json:"plan_code"`
		Days           int    `json:"days"`
	}
	k.Write(mux, "POST /ops/v1/subscribers/{id}/override", opskit.Op{Perm: "subscription.override.grant", TargetType: "subscriber", TargetPath: "id",
		Params: func(r *opskit.Request) (map[string]any, error) {
			id, err := r.ID("id")
			if err != nil {
				return nil, err
			}
			var b body
			err = r.Decode(&b)
			return map[string]any{"subscriber_id": id.String(), "subscriber_type": b.SubscriberType, "plan_code": b.PlanCode, "days": b.Days}, err
		},
		Run: func(ctx context.Context, r *opskit.Request) (opskit.Result, error) {
			id, err := r.ID("id")
			if err != nil {
				return opskit.Result{}, err
			}
			var b body
			if err := r.Decode(&b); err != nil {
				return opskit.Result{}, err
			}
			// The approval is single-use, so its id names the operation.
			key := uuid.Nil
			if r.P.Approval != nil {
				key = r.P.Approval.ID
			}
			st, err := grant.Grant(ctx, override.Input{SubscriberType: b.SubscriberType, SubscriberID: id, PlanCode: b.PlanCode, Days: b.Days, Key: key})
			switch {
			case errors.Is(err, apperrors.ErrInvalidInput):
				return opskit.Result{}, opskit.ErrInvalid
			case errors.Is(err, apperrors.ErrConflict):
				return opskit.Result{}, opskit.Errorf(http.StatusConflict, "conflict", "the subscriber has another plan, or an unpaid one")
			case err != nil:
				return opskit.Result{}, err
			}
			return opskit.Result{Body: map[string]any{"subscription_id": st.Sub.ID, "plan": st.Plan.Code, "status": st.Sub.Status,
				"current_period_end": st.Sub.CurrentPeriodEnd},
				Details: map[string]any{"plan_code": b.PlanCode, "days": b.Days, "subscriber_type": b.SubscriberType}}, nil
		}})
}
