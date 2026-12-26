package httpapi

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/devcldkai229/glitch/libs/go/platform/opskit"
	app "github.com/devcldkai229/glitch/services/payment/internal/application/intents"
	"github.com/devcldkai229/glitch/services/payment/internal/domain/payment"
)

func opsErr(err error) error {
	switch {
	case errors.Is(err, app.ErrInvalid):
		return opskit.Errorf(http.StatusBadRequest, "invalid_input", err.Error())
	case errors.Is(err, app.ErrNotFound):
		return opskit.ErrNotFound
	case errors.Is(err, app.ErrConflict), errors.Is(err, payment.ErrTransition):
		return opskit.Errorf(http.StatusConflict, "conflict", err.Error())
	}
	return err
}

const opsIntentCols = `id, owner, owner_ref, payer_id, amount_minor, currency, method, purpose, description, state, link_state,
	failure_code, late_success, provider_ref::text AS provider_ref, card_brand, card_last4, created_at, updated_at, version`

const opsRefundCols = `id, intent_id, amount_minor, reason, requested_by, state, attempts, failure_code, provider_ref, created_at, updated_at`

// registerOps mounts /ops/v1 (contracts/ops/payment-ops.md). The operator is
// always the verified subject of the ops token.
func registerOps(mux *http.ServeMux, d Deps) {
	k := d.Ops
	k.MountCommon(mux)
	k.DeadLetters(mux, "payment")
	k.Read(mux, "GET /ops/v1/intents", "payment.intent.read", func(ctx context.Context, r *opskit.Request) (any, error) {
		q := r.URL.Query()
		cur, err := r.Cursor()
		if err != nil {
			return nil, err
		}
		ts := [2]*time.Time{}
		for i, name := range []string{"from", "to"} {
			if v := q.Get(name); v != "" {
				t, err := time.Parse(time.RFC3339, v)
				if err != nil {
					return nil, opskit.ErrInvalid
				}
				ts[i] = &t
			}
		}
		var payer *uuid.UUID
		if v := q.Get("payer"); v != "" {
			id, err := uuid.Parse(v)
			if err != nil {
				return nil, opskit.ErrInvalid
			}
			payer = &id
		}
		limit := r.Limit(50, 100)
		items, err := opskit.Rows(ctx, k.Pool, `SELECT `+opsIntentCols+` FROM payment.payment_intents
			WHERE ($1 = '' OR owner = $1) AND ($2 = '' OR state = $2) AND ($3 = '' OR method = $3)
			  AND ($4::timestamptz IS NULL OR created_at >= $4) AND ($5::timestamptz IS NULL OR created_at < $5)
			  AND ($6::uuid IS NULL OR payer_id = $6)
			  AND ($7::uuid IS NULL OR (created_at, id) < (SELECT created_at, id FROM payment.payment_intents WHERE id = $7))
			ORDER BY created_at DESC, id DESC LIMIT $8`,
			q.Get("owner"), q.Get("status"), q.Get("provider"), ts[0], ts[1], payer, cur, limit)
		return opskit.Page(items, limit), err
	})
	k.Read(mux, "GET /ops/v1/refunds", "payment.intent.read", func(ctx context.Context, r *opskit.Request) (any, error) {
		items, err := opskit.Rows(ctx, k.Pool, `SELECT `+opsRefundCols+` FROM payment.refunds
			WHERE ($1 = '' OR state = $1) ORDER BY created_at DESC, id DESC LIMIT $2`, r.URL.Query().Get("status"), r.Limit(50, 100))
		return map[string]any{"items": items}, err
	})
	k.Read(mux, "GET /ops/v1/intents/{id}", "payment.intent.read", func(ctx context.Context, r *opskit.Request) (any, error) {
		id, err := r.ID("id")
		if err != nil {
			return nil, err
		}
		it, err := opskit.Row(ctx, k.Pool, `SELECT `+opsIntentCols+` FROM payment.payment_intents WHERE id = $1`, id)
		if err != nil {
			return nil, err
		}
		tr, err := opskit.Rows(ctx, k.Pool, `SELECT from_state, to_state, source, reason, created_at
			FROM payment.intent_transitions WHERE intent_id = $1 ORDER BY id LIMIT 200`, id)
		if err != nil {
			return nil, err
		}
		rf, err := opskit.Rows(ctx, k.Pool, `SELECT `+opsRefundCols+` FROM payment.refunds WHERE intent_id = $1 ORDER BY created_at DESC`, id)
		if err != nil {
			return nil, err
		}
		return map[string]any{"intent": it, "transitions": tr, "refunds": rf}, nil
	})

	type refundBody struct {
		Reason string `json:"reason"`
	}
	k.Write(mux, "POST /ops/v1/intents/{id}/refunds", opskit.Op{Perm: "payment.refund.create", TargetType: "intent", TargetPath: "id",
		Params: func(r *opskit.Request) (map[string]any, error) {
			id, err := r.ID("id")
			if err != nil {
				return nil, err
			}
			var b refundBody
			err = r.Decode(&b)
			return map[string]any{"intent_id": id.String(), "reason": b.Reason}, err
		},
		Run: func(ctx context.Context, r *opskit.Request) (opskit.Result, error) {
			id, err := r.ID("id")
			if err != nil {
				return opskit.Result{}, err
			}
			var b refundBody
			if err := r.Decode(&b); err != nil {
				return opskit.Result{}, err
			}
			if b.Reason != "OPERATOR" && b.Reason != "DUPLICATE_PAYMENT" && b.Reason != "LATE_PAYMENT" {
				return opskit.Result{}, opskit.Errorf(http.StatusBadRequest, "invalid_input", "unknown refund reason")
			}
			it, err := d.Service.RequestRefund(ctx, app.RefundInput{Intent: id, Key: r.P.IdempotencyKey,
				Reason: b.Reason, RequestedBy: "operator:" + r.P.Claims.StaffID.String()})
			if err != nil {
				return opskit.Result{}, opsErr(err)
			}
			return opskit.Result{Body: intentJSON(it)}, nil
		}})
	k.Write(mux, "POST /ops/v1/refunds/{id}/retry", opskit.Op{Perm: "payment.refund.retry", TargetType: "refund", TargetPath: "id",
		Run: func(ctx context.Context, r *opskit.Request) (opskit.Result, error) {
			id, err := r.ID("id")
			if err != nil {
				return opskit.Result{}, err
			}
			rf, err := d.Service.RetryRefund(ctx, id, "operator:"+r.P.Claims.StaffID.String())
			if err != nil {
				return opskit.Result{}, opsErr(err)
			}
			return opskit.Result{Body: refundJSON(&rf)}, nil
		}})

	type settleBody struct {
		BankReference string `json:"bank_reference"`
	}
	k.Write(mux, "POST /ops/v1/refunds/{id}/manual-settle", opskit.Op{Perm: "payment.refund.manual_settle", TargetType: "refund", TargetPath: "id",
		Params: func(r *opskit.Request) (map[string]any, error) {
			id, err := r.ID("id")
			if err != nil {
				return nil, err
			}
			var b settleBody
			err = r.Decode(&b)
			return map[string]any{"refund_id": id.String(), "bank_reference": b.BankReference}, err
		},
		Run: func(ctx context.Context, r *opskit.Request) (opskit.Result, error) {
			id, err := r.ID("id")
			if err != nil {
				return opskit.Result{}, err
			}
			var b settleBody
			if err := r.Decode(&b); err != nil {
				return opskit.Result{}, err
			}
			it, err := d.Service.SettleRefundManually(ctx, id, "operator:"+r.P.Claims.StaffID.String(), b.BankReference)
			if err != nil {
				return opskit.Result{}, opsErr(err)
			}
			return opskit.Result{Body: intentJSON(it)}, nil
		}})
}
