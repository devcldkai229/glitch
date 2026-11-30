package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	app "github.com/devcldkai229/glitch/services/commerce/internal/application/flares"
	"github.com/devcldkai229/glitch/services/commerce/internal/auth"
	"github.com/devcldkai229/glitch/services/commerce/internal/ports"
)

// RegisterFlares wires the Flares routes (GL-ADR-042). Simulated credits only.
func RegisterFlares(svc *app.Service) func(mux *http.ServeMux, authMW, internalMW func(http.Handler) http.Handler) {
	return func(mux *http.ServeMux, authMW, internalMW func(http.Handler) http.Handler) {
		h := func(pattern string, fn func(http.ResponseWriter, *http.Request, app.Principal)) {
			mux.Handle(pattern, authMW(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				p, ok := auth.PrincipalFrom(r.Context())
				if !ok {
					writeError(w, http.StatusUnauthorized, "unauthorized", "missing principal")
					return
				}
				w.Header().Set("Cache-Control", "no-store")
				fn(w, r, app.Principal{Issuer: p.Issuer, Subject: p.Subject})
			})))
		}
		h("GET /v1/wallet", func(w http.ResponseWriter, r *http.Request, p app.Principal) {
			v, err := svc.Wallet(r.Context(), p)
			if err != nil {
				writeFlaresError(w, err)
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"balance": v.Balance, "unit": "FLARE_CREDIT", "simulated": true,
				"claimed_today": v.ClaimedToday, "daily_grant": v.DailyGrant, "cap": v.Cap,
				"next_grant_at": v.NextGrantAt.Format(time.RFC3339)})
		})
		h("POST /v1/wallet/daily-grant", func(w http.ResponseWriter, r *http.Request, p app.Principal) {
			g, err := svc.ClaimDaily(r.Context(), p)
			if err != nil {
				writeFlaresError(w, err)
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"granted": g.Granted, "balance": g.Balance, "already_claimed": g.Already})
		})
		h("GET /v1/gifts", func(w http.ResponseWriter, r *http.Request, p app.Principal) {
			gs, err := svc.Catalog(r.Context(), p)
			if err != nil {
				writeFlaresError(w, err)
				return
			}
			items := make([]map[string]any, len(gs))
			for i, g := range gs {
				items[i] = map[string]any{"id": g.ID, "sku": g.SKU, "name": map[string]string{"en": g.NameEN, "vi": g.NameVI},
					"price": g.Price, "tier": g.Tier, "rarity": g.Rarity, "effect": map[string]any{"item_id": g.EffectItemID, "revision": g.EffectRevision}}
			}
			writeJSON(w, http.StatusOK, map[string]any{"items": items})
		})
		h("POST /v1/broadcasts/{id}/gifts", func(w http.ResponseWriter, r *http.Request, p app.Principal) {
			bid, err := uuid.Parse(r.PathValue("id"))
			if err != nil {
				writeError(w, http.StatusBadRequest, "invalid_input", "id must be a UUID")
				return
			}
			var b struct {
				GiftID   uuid.UUID `json:"gift_id"`
				Quantity int       `json:"quantity"`
			}
			if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&b); err != nil {
				writeError(w, http.StatusBadRequest, "invalid_input", "invalid JSON body")
				return
			}
			key := r.Header.Get("Idempotency-Key")
			if key == "" {
				writeError(w, http.StatusPreconditionRequired, "idempotency_key_required", "Idempotency-Key header is required")
				return
			}
			rc, replay, err := svc.Send(r.Context(), app.SendInput{Principal: p, Broadcast: bid, Gift: b.GiftID, Quantity: b.Quantity, Key: key})
			if err != nil {
				writeFlaresError(w, err)
				return
			}
			status := http.StatusCreated
			if replay {
				status = http.StatusOK
				w.Header().Set("Idempotent-Replayed", "true")
			}
			body := receiptJSON(rc)
			body["balance"] = rc.BalanceAfter
			writeJSON(w, status, body)
		})
		h("GET /v1/me/gift-receipts", func(w http.ResponseWriter, r *http.Request, p app.Principal) {
			var before *time.Time
			var beforeID *uuid.UUID
			if c := r.URL.Query().Get("cursor"); c != "" {
				t, id, ok := parseCursor(c)
				if !ok {
					writeError(w, http.StatusBadRequest, "invalid_input", "bad cursor")
					return
				}
				before, beforeID = &t, &id
			}
			limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
			if limit <= 0 || limit > 50 {
				limit = 20
			}
			rs, err := svc.Receipts(r.Context(), p, before, beforeID, limit)
			if err != nil {
				writeFlaresError(w, err)
				return
			}
			items := make([]map[string]any, len(rs))
			for i, x := range rs {
				items[i] = receiptJSON(x)
			}
			var next any
			if n := len(rs); n == limit {
				next = rs[n-1].CreatedAt.Format(time.RFC3339Nano) + "_" + rs[n-1].ID.String()
			}
			writeJSON(w, http.StatusOK, map[string]any{"items": items, "next_cursor": next})
		})

		// Support tooling (internal key): refund once, ledger health.
		mux.Handle("POST /internal/v1/gift-sends/{id}/refund", internalMW(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			sid, err := uuid.Parse(r.PathValue("id"))
			if err != nil {
				writeError(w, http.StatusBadRequest, "invalid_input", "id must be a UUID")
				return
			}
			var b struct {
				OperatorID uuid.UUID `json:"operator_id"`
			}
			if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&b); err != nil || b.OperatorID == uuid.Nil {
				writeError(w, http.StatusBadRequest, "invalid_input", "operator_id is required")
				return
			}
			rc, err := svc.Refund(r.Context(), sid, b.OperatorID)
			if err != nil {
				writeFlaresError(w, err)
				return
			}
			writeJSON(w, http.StatusOK, receiptJSON(rc))
		})))
		mux.Handle("GET /internal/v1/reconciliation", internalMW(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			rep, err := svc.Reconcile(r.Context())
			if err != nil {
				writeFlaresError(w, err)
				return
			}
			ms := make([]map[string]any, len(rep.Mismatches))
			for i, m := range rep.Mismatches {
				ms[i] = map[string]any{"account_id": m.AccountID, "cached": m.Cached, "entries": m.Entries}
			}
			writeJSON(w, http.StatusOK, map[string]any{"accounts": rep.Accounts, "mismatches": ms, "imbalance": rep.Imbalance})
		})))
	}
}

// parseCursor reads "<RFC3339Nano>_<uuid>".
func parseCursor(c string) (time.Time, uuid.UUID, bool) {
	i := strings.LastIndexByte(c, '_')
	if i < 0 {
		return time.Time{}, uuid.Nil, false
	}
	t, err := time.Parse(time.RFC3339Nano, c[:i])
	id, err2 := uuid.Parse(c[i+1:])
	return t, id, err == nil && err2 == nil
}

func receiptJSON(r ports.Receipt) map[string]any {
	return map[string]any{"id": r.ID, "transaction_id": r.TransactionID, "broadcast_id": r.BroadcastID, "recipient_id": r.RecipientID,
		"gift_id": r.GiftID, "sku": r.SKU, "quantity": r.Quantity, "unit_price": r.UnitPrice, "total": r.Total,
		"effect": map[string]any{"item_id": r.EffectItemID, "revision": r.EffectRevision}, "state": r.State,
		"created_at": r.CreatedAt.Format(time.RFC3339Nano)}
}

func writeFlaresError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, app.ErrInvalid):
		writeError(w, http.StatusBadRequest, "invalid_input", "invalid request")
	case errors.Is(err, app.ErrNotFound):
		writeError(w, http.StatusNotFound, "not_found", "not found")
	case errors.Is(err, app.ErrInactive):
		writeError(w, http.StatusForbidden, "inactive", "account not active")
	case errors.Is(err, app.ErrConflict):
		writeError(w, http.StatusConflict, "idempotency_conflict", "this Idempotency-Key was used for a different request")
	case errors.Is(err, app.ErrInsufficient):
		writeError(w, http.StatusConflict, "insufficient_credits", "not enough Flares")
	case errors.Is(err, app.ErrNotLive):
		writeError(w, http.StatusConflict, "not_live", "the broadcast is not live")
	case errors.Is(err, app.ErrGiftsOff):
		writeError(w, http.StatusConflict, "gifts_disabled", "the host turned gifts off")
	case errors.Is(err, app.ErrUnavailable):
		w.Header().Set("Retry-After", "2")
		writeError(w, http.StatusServiceUnavailable, "unavailable", "a dependency is unavailable; retry")
	default:
		writeError(w, http.StatusInternalServerError, "internal", "internal error")
	}
}
