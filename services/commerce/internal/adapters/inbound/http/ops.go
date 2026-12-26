package httpapi

import (
	"context"
	"errors"
	"net/http"

	"github.com/devcldkai229/glitch/libs/go/platform/opskit"
	app "github.com/devcldkai229/glitch/services/commerce/internal/application/flares"
	"github.com/devcldkai229/glitch/services/commerce/internal/ports"
)

// RegisterOps mounts /ops/v1 (contracts/ops/commerce-ops.md). The operator is
// always the verified subject of the ops token.
func RegisterOps(mux *http.ServeMux, k *opskit.Kit, svc *app.Service) {
	k.MountCommon(mux)
	k.DeadLetters(mux, "commerce")
	k.Read(mux, "GET /ops/v1/wallets/{user_id}", "commerce.wallet.read", func(ctx context.Context, r *opskit.Request) (any, error) {
		id, err := r.ID("user_id")
		if err != nil {
			return nil, err
		}
		accounts, err := opskit.Rows(ctx, k.Pool, `SELECT id, unit_code, purpose, balance_cache AS balance, state, updated_at
			FROM commerce.wallet_accounts WHERE owner_type = 'USER' AND owner_id = $1 ORDER BY id`, id)
		if err != nil {
			return nil, err
		}
		if len(accounts) == 0 {
			return nil, opskit.ErrNotFound
		}
		entries, err := opskit.Rows(ctx, k.Pool, `SELECT e.id, e.account_id, e.unit_code, e.delta_units, e.created_at,
				t.business_type, t.business_id
			FROM commerce.ledger_entries e JOIN commerce.ledger_transactions t ON t.id = e.transaction_id
			WHERE e.account_id IN (SELECT id FROM commerce.wallet_accounts WHERE owner_type = 'USER' AND owner_id = $1)
			ORDER BY e.created_at DESC, e.id DESC LIMIT 50`, id)
		if err != nil {
			return nil, err
		}
		sends, err := opskit.Rows(ctx, k.Pool, `SELECT s.id, s.recipient_id, s.broadcast_id, g.sku AS gift_sku, s.quantity,
				s.total_units, s.state, s.created_at
			FROM commerce.gift_sends s JOIN commerce.gift_definitions g ON g.id = s.gift_id
			WHERE s.sender_id = $1 ORDER BY s.created_at DESC, s.id DESC LIMIT 50`, id)
		if err != nil {
			return nil, err
		}
		return map[string]any{"account": accounts[0], "balance": accounts[0]["balance"], "recent_entries": entries, "gift_sends": sends}, nil
	})
	k.Read(mux, "GET /ops/v1/gift-sends/{id}", "commerce.wallet.read", func(ctx context.Context, r *opskit.Request) (any, error) {
		id, err := r.ID("id")
		if err != nil {
			return nil, err
		}
		return opskit.Row(ctx, k.Pool, `SELECT s.id, s.sender_id, s.recipient_id, s.broadcast_id, g.sku AS gift_sku, g.name AS gift_name,
				s.quantity, s.unit_price, s.total_units, s.state, s.ledger_transaction_id, s.refund_transaction_id, s.created_at, s.updated_at
			FROM commerce.gift_sends s JOIN commerce.gift_definitions g ON g.id = s.gift_id WHERE s.id = $1`, id)
	})
	k.Read(mux, "GET /ops/v1/reconciliation", "commerce.reconciliation.read", func(ctx context.Context, _ *opskit.Request) (any, error) {
		rep, err := svc.Reconcile(ctx)
		if err != nil {
			return nil, err
		}
		ms := make([]map[string]any, len(rep.Mismatches))
		for i, m := range rep.Mismatches {
			ms[i] = map[string]any{"account_id": m.AccountID, "cached": m.Cached, "entries": m.Entries}
		}
		return map[string]any{"accounts": rep.Accounts, "mismatches": ms, "imbalance": rep.Imbalance}, nil
	})
	k.Write(mux, "POST /ops/v1/gift-sends/{id}/refund", opskit.Op{Perm: "commerce.gift.refund", TargetType: "gift_send", TargetPath: "id",
		Params: func(r *opskit.Request) (map[string]any, error) {
			id, err := r.ID("id")
			return map[string]any{"gift_send_id": id.String()}, err
		},
		Run: func(ctx context.Context, r *opskit.Request) (opskit.Result, error) {
			id, err := r.ID("id")
			if err != nil {
				return opskit.Result{}, err
			}
			rc, err := svc.Refund(ctx, id, r.P.Claims.StaffID)
			if errors.Is(err, ports.ErrNotFound) || errors.Is(err, app.ErrNotFound) {
				return opskit.Result{}, opskit.ErrNotFound
			}
			if err != nil {
				return opskit.Result{}, err
			}
			return opskit.Result{Body: receiptJSON(rc)}, nil
		}})
}
