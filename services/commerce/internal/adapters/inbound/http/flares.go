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
	"github.com/devcldkai229/glitch/services/commerce/internal/domain/coins"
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
			vs, err := svc.Vouchers(r.Context(), p)
			if err != nil {
				writeFlaresError(w, err)
				return
			}
			vouchers := make([]map[string]any, len(vs))
			for i, x := range vs {
				vouchers[i] = map[string]any{"gift_sku": x.GiftSKU, "uses_left": x.UsesLeft}
			}
			writeJSON(w, http.StatusOK, map[string]any{"balance": v.Balance, "unit": "FLARE_CREDIT", "simulated": true,
				"claimed_today": v.ClaimedToday, "daily_grant": v.DailyGrant, "cap": v.Cap,
				"next_grant_at": v.NextGrantAt.Format(time.RFC3339), "vouchers": vouchers})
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
				GiftID     uuid.UUID `json:"gift_id"`
				Quantity   int       `json:"quantity"`
				UseVoucher bool      `json:"use_voucher"`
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
			rc, replay, err := svc.Send(r.Context(), app.SendInput{Principal: p, Broadcast: bid, Gift: b.GiftID, Quantity: b.Quantity, Key: key,
				UseVoucher: b.UseVoucher})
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

		// Coin top-ups (GL-ADR-043).
		h("GET /v1/topups/offer", func(w http.ResponseWriter, r *http.Request, p app.Principal) {
			v, err := svc.TopupOffer(r.Context(), p)
			if err != nil {
				writeFlaresError(w, err)
				return
			}
			pkgs := make([]map[string]any, len(v.Packages))
			for i, x := range v.Packages {
				bonus := int64(0)
				if v.First {
					bonus = coins.Bonus(x.Coins, v.FirstBonusPercent)
				}
				pkgs[i] = map[string]any{"code": x.Code, "coins": x.Coins, "amount_vnd": x.AmountVND, "bonus": bonus}
			}
			var gift any
			if g := v.WelcomeGift; g != nil && v.First {
				gift = map[string]any{"id": g.ID, "sku": g.SKU, "name": map[string]string{"en": g.NameEN, "vi": g.NameVI},
					"effect": map[string]any{"item_id": g.EffectItemID, "revision": g.EffectRevision}}
			}
			methods := []string{coins.MethodCard}
			if v.PayOS {
				methods = append(methods, coins.MethodPayOS)
			}
			writeJSON(w, http.StatusOK, map[string]any{"packages": pkgs, "first_topup": v.First, "bonus_percent": v.FirstBonusPercent,
				"welcome_gift": gift, "methods": methods, "currency": "VND"})
		})
		h("POST /v1/topups", func(w http.ResponseWriter, r *http.Request, p app.Principal) {
			var b struct {
				Package string `json:"package"`
				Method  string `json:"method"`
				Card    *struct {
					Number string `json:"number"`
					CVC    string `json:"cvc"`
					Name   string `json:"name"`
					Expiry string `json:"expiry"`
				} `json:"card"`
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
			in := app.TopupInput{Principal: p, Package: b.Package, Method: b.Method, Key: key}
			if b.Card != nil {
				in.Card = coins.CardInput{Number: b.Card.Number, CVC: b.Card.CVC, Name: b.Card.Name, Expiry: b.Card.Expiry}
			}
			o, replay, err := svc.Topup(r.Context(), in)
			if err != nil {
				writeFlaresError(w, err)
				return
			}
			status := http.StatusCreated
			if replay {
				status = http.StatusOK
				w.Header().Set("Idempotent-Replayed", "true")
			}
			writeJSON(w, status, orderJSON(o))
		})
		h("GET /v1/topups/{id}", func(w http.ResponseWriter, r *http.Request, p app.Principal) {
			id, err := uuid.Parse(r.PathValue("id"))
			if err != nil {
				writeError(w, http.StatusBadRequest, "invalid_input", "id must be a UUID")
				return
			}
			o, err := svc.TopupOrder(r.Context(), p, id)
			if err != nil {
				writeFlaresError(w, err)
				return
			}
			writeJSON(w, http.StatusOK, orderJSON(o))
		})
		h("POST /v1/topups/{id}/confirm", func(w http.ResponseWriter, r *http.Request, p app.Principal) {
			id, err := uuid.Parse(r.PathValue("id"))
			if err != nil {
				writeError(w, http.StatusBadRequest, "invalid_input", "id must be a UUID")
				return
			}
			o, err := svc.Confirm(r.Context(), p, id)
			if err != nil {
				writeFlaresError(w, err)
				return
			}
			writeJSON(w, http.StatusOK, orderJSON(o))
		})

		// Cosmetic packs bought with Coins (GL-ADR-057).
		h("POST /v1/pack-orders", func(w http.ResponseWriter, r *http.Request, p app.Principal) {
			var b struct {
				Pack string `json:"pack"`
			}
			if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<10)).Decode(&b); err != nil {
				writeError(w, http.StatusBadRequest, "invalid_input", "invalid JSON body")
				return
			}
			key := r.Header.Get("Idempotency-Key")
			if key == "" {
				writeError(w, http.StatusPreconditionRequired, "idempotency_key_required", "Idempotency-Key header is required")
				return
			}
			o, replay, err := svc.BuyPack(r.Context(), app.BuyPackInput{Principal: p, Pack: b.Pack, Key: key})
			if err != nil {
				writeFlaresError(w, err)
				return
			}
			status := http.StatusCreated
			if replay {
				status = http.StatusOK
				w.Header().Set("Idempotent-Replayed", "true")
			}
			writeJSON(w, status, packOrderJSON(o))
		})
		h("GET /v1/pack-orders/{id}", func(w http.ResponseWriter, r *http.Request, p app.Principal) {
			id, err := uuid.Parse(r.PathValue("id"))
			if err != nil {
				writeError(w, http.StatusBadRequest, "invalid_input", "id must be a UUID")
				return
			}
			o, _, err := svc.PackOrder(r.Context(), p, id, false)
			if err != nil {
				writeFlaresError(w, err)
				return
			}
			writeJSON(w, http.StatusOK, packOrderJSON(o))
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

func orderJSON(o ports.TopupOrder) map[string]any {
	out := map[string]any{"id": o.ID, "package": o.Package, "coins": o.Coins, "bonus_coins": o.BonusCoins, "amount_vnd": o.AmountVND,
		"method": o.Method, "state": o.State, "first_topup": o.FirstTopup, "created_at": o.CreatedAt.Format(time.RFC3339Nano)}
	if o.CardLast4 != "" {
		out["card"] = map[string]string{"brand": o.CardBrand, "last4": o.CardLast4}
	}
	if o.CheckoutURL != "" && o.State == "PENDING" {
		out["checkout_url"] = o.CheckoutURL
	}
	if o.WelcomeGiftSKU != "" {
		out["welcome_gift_sku"] = o.WelcomeGiftSKU
	}
	if o.RefundReason != "" {
		out["refund_reason"] = o.RefundReason // REFUNDED: why the money went back (GL-ADR-058)
	}
	if o.PaidAt != nil {
		out["paid_at"] = o.PaidAt.Format(time.RFC3339Nano)
	}
	if o.State == "PAID" && o.Balance > 0 {
		out["balance"] = o.Balance
	}
	return out
}

func packOrderJSON(o ports.PackOrder) map[string]any {
	out := map[string]any{"id": o.ID, "pack": o.Pack, "price_coins": o.PriceCoins, "state": o.State, "failure_code": nil,
		"balance": o.Balance, "created_at": o.CreatedAt.UTC().Format(time.RFC3339Nano), "completed_at": nil}
	if o.FailureCode != "" {
		out["failure_code"] = o.FailureCode
	}
	if o.CompletedAt != nil {
		out["completed_at"] = o.CompletedAt.UTC().Format(time.RFC3339Nano)
	}
	return out
}

func writeFlaresError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, app.ErrPacksOff):
		writeError(w, http.StatusServiceUnavailable, "pack_sales_unavailable", "pack sales are not available")
	case errors.Is(err, app.ErrNotForSale):
		writeError(w, http.StatusConflict, "not_for_sale", "this pack is not for sale")
	case errors.Is(err, app.ErrAlreadyOwned):
		writeError(w, http.StatusConflict, "already_owned", "you already own every item of this pack")
	case errors.Is(err, app.ErrCard):
		writeError(w, http.StatusUnprocessableEntity, "card_invalid", "check the card number, security code, name and expiry")
	case errors.Is(err, app.ErrCardDeclined):
		writeError(w, http.StatusPaymentRequired, "card_declined", "the card was declined; try another card")
	case errors.Is(err, app.ErrCardExpired):
		writeError(w, http.StatusUnprocessableEntity, "card_expired", "the card has expired")
	case errors.Is(err, app.ErrPayOSOff):
		writeError(w, http.StatusServiceUnavailable, "payos_unavailable", "PayOS is not available")
	case errors.Is(err, app.ErrPaymentsOff):
		writeError(w, http.StatusServiceUnavailable, "payments_unavailable", "top-ups are not available")
	case errors.Is(err, app.ErrNoVoucher):
		writeError(w, http.StatusConflict, "no_voucher", "no free send of this gift left")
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
