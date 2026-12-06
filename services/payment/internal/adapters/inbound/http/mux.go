// Package httpapi is the Payment Service HTTP adapter (GL-ADR-053, 058).
// Every business route is internal (owner services and operators with this
// service's internal key). The one public route is the PayOS webhook, which
// is authenticated by its signature and routed from the edge alone.
package httpapi

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/devcldkai229/glitch/services/payment/internal/adapters/outbound/payos"
	"github.com/devcldkai229/glitch/services/payment/internal/adapters/outbound/postgres"
	app "github.com/devcldkai229/glitch/services/payment/internal/application/intents"
	"github.com/devcldkai229/glitch/services/payment/internal/domain/payment"
	"github.com/devcldkai229/glitch/services/payment/internal/metrics"
	"github.com/devcldkai229/glitch/services/payment/internal/ports"
)

// Deps are the handler's dependencies.
type Deps struct {
	Service     *app.Service
	Store       *postgres.Store
	DB          *pgxpool.Pool
	InternalKey string
	// WebhookKey is the PayOS checksum key ("" when PayOS is off: the
	// webhook answers 503).
	WebhookKey string
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, code, msg string) {
	writeJSON(w, status, map[string]string{"error": code, "message": msg})
}

// requireKey gates internal routes; an empty configured key answers 503.
func requireKey(expected string, next http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if expected == "" {
			writeError(w, http.StatusServiceUnavailable, "unavailable", "internal API not configured")
			return
		}
		if subtle.ConstantTimeCompare([]byte(r.Header.Get("X-Glitch-Internal-Key")), []byte(expected)) != 1 {
			writeError(w, http.StatusUnauthorized, "unauthorized", "invalid internal key")
			return
		}
		next(w, r)
	})
}

func fail(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, app.ErrInvalid):
		writeError(w, http.StatusBadRequest, "invalid_input", err.Error())
	case errors.Is(err, app.ErrNotFound):
		writeError(w, http.StatusNotFound, "not_found", "no such intent")
	case errors.Is(err, app.ErrConflict), errors.Is(err, payment.ErrTransition):
		writeError(w, http.StatusConflict, "conflict", err.Error())
	case errors.Is(err, app.ErrPayOSOff):
		writeError(w, http.StatusServiceUnavailable, "payos_off", "PayOS is not configured")
	default:
		writeError(w, http.StatusServiceUnavailable, "unavailable", "payment provider unavailable")
	}
}

func refundJSON(r *ports.Refund) any {
	if r == nil {
		return nil
	}
	out := map[string]any{"id": r.ID, "state": r.State, "reason": r.Reason, "amount_minor": r.AmountMinor,
		"attempts": r.Attempts, "created_at": r.CreatedAt.UTC().Format(time.RFC3339Nano)}
	if r.FailureCode != "" {
		out["failure_code"] = r.FailureCode
	}
	return out
}

func intentJSON(i ports.Intent) map[string]any {
	out := map[string]any{"id": i.ID, "owner": i.Owner, "owner_ref": i.OwnerRef, "payer_id": i.Payer, "amount_minor": i.AmountMinor,
		"currency": i.Currency, "method": i.Method, "purpose": i.Purpose, "state": i.State, "checkout_url": nil, "card_brand": nil,
		"card_last4": nil, "failure_code": nil, "link_state": i.LinkState, "late": i.LateSuccess, "refund": refundJSON(i.Refund),
		"created_at": i.CreatedAt.UTC().Format(time.RFC3339Nano), "version": i.Version}
	if i.CheckoutURL != "" {
		out["checkout_url"] = i.CheckoutURL
	}
	if i.CardLast4 != "" {
		out["card_brand"], out["card_last4"] = i.CardBrand, i.CardLast4
	}
	if i.FailureCode != "" {
		out["failure_code"] = i.FailureCode
	}
	if i.ExpiresAt != nil {
		out["expires_at"] = i.ExpiresAt.UTC().Format(time.RFC3339Nano)
	}
	if i.ProviderRef != nil {
		out["provider_ref"] = *i.ProviderRef
	}
	if i.PaymentMethodID != nil {
		out["payment_method_id"] = i.PaymentMethodID.String()
	}
	return out
}

// NewMux registers health, the internal routes and the PayOS webhook.
func NewMux(d Deps) *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health/live", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("ok")) })
	mux.HandleFunc("GET /health/ready", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if d.DB == nil || d.DB.Ping(ctx) != nil {
			writeError(w, http.StatusServiceUnavailable, "unavailable", "database not reachable")
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "ready"})
	})
	id := func(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
		v, err := uuid.Parse(r.PathValue("id"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "id is a uuid")
		}
		return v, err == nil
	}
	mux.Handle("POST /internal/v1/intents", requireKey(d.InternalKey, func(w http.ResponseWriter, r *http.Request) {
		var b struct {
			Owner       string    `json:"owner"`
			OwnerRef    string    `json:"owner_ref"`
			PayerID     uuid.UUID `json:"payer_id"`
			AmountMinor int64     `json:"amount_minor"`
			Method      string    `json:"method"`
			Description string    `json:"description"`
			Purpose     string    `json:"purpose"`
			ReturnURL   string    `json:"return_url"`
			// A saved card of the holder (GL-ADR-059) instead of a card form.
			PaymentMethodID *uuid.UUID `json:"payment_method_id"`
			HolderType      string     `json:"holder_type"`
			HolderID        uuid.UUID  `json:"holder_id"`
			Card            *struct {
				Number, CVC, Name, Expiry string
			} `json:"card"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&b); err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "invalid JSON")
			return
		}
		in := app.CreateInput{Owner: b.Owner, OwnerRef: b.OwnerRef, Payer: b.PayerID, AmountMinor: b.AmountMinor,
			Method: b.Method, Description: b.Description, Purpose: b.Purpose, ReturnURL: b.ReturnURL,
			PaymentMethodID: b.PaymentMethodID, HolderType: b.HolderType, HolderID: b.HolderID}
		if b.Card != nil {
			in.Card = payment.CardInput{Number: b.Card.Number, CVC: b.Card.CVC, Name: b.Card.Name, Expiry: b.Card.Expiry}
		}
		it, created, err := d.Service.Create(r.Context(), in)
		if err != nil {
			fail(w, err)
			return
		}
		status := http.StatusOK
		switch {
		case it.State == payment.StatePending && it.CheckoutURL == "":
			status = http.StatusAccepted // the provider did not answer: reconciling
		case created:
			status = http.StatusCreated
		}
		writeJSON(w, status, intentJSON(it))
	}))
	// The intent of an owner's record (orphan sweeps after a lost response).
	mux.Handle("GET /internal/v1/intents", requireKey(d.InternalKey, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("owner") == "" || q.Get("owner_ref") == "" {
			writeError(w, http.StatusBadRequest, "invalid_input", "owner and owner_ref are required")
			return
		}
		it, err := d.Service.ByOwnerRef(r.Context(), q.Get("owner"), q.Get("owner_ref"))
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, intentJSON(it))
	}))
	mux.Handle("GET /internal/v1/intents/{id}", requireKey(d.InternalKey, func(w http.ResponseWriter, r *http.Request) {
		v, ok := id(w, r)
		if !ok {
			return
		}
		it, err := d.Service.Get(r.Context(), v, r.URL.Query().Get("refresh") == "1")
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, intentJSON(it))
	}))
	mux.Handle("POST /internal/v1/intents/{id}/cancel", requireKey(d.InternalKey, func(w http.ResponseWriter, r *http.Request) {
		v, ok := id(w, r)
		if !ok {
			return
		}
		it, err := d.Service.Cancel(r.Context(), v)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, intentJSON(it))
	}))
	mux.Handle("POST /internal/v1/intents/{id}/refunds", requireKey(d.InternalKey, func(w http.ResponseWriter, r *http.Request) {
		v, ok := id(w, r)
		if !ok {
			return
		}
		var b struct {
			Reason      string `json:"reason"`
			RequestedBy string `json:"requested_by"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&b); err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "invalid JSON")
			return
		}
		it, err := d.Service.RequestRefund(r.Context(), app.RefundInput{Intent: v, Key: r.Header.Get("Idempotency-Key"),
			Reason: b.Reason, RequestedBy: b.RequestedBy})
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, intentJSON(it))
	}))
	mux.Handle("POST /internal/v1/refunds/{id}/retry", requireKey(d.InternalKey, func(w http.ResponseWriter, r *http.Request) {
		v, ok := id(w, r)
		if !ok {
			return
		}
		var b struct {
			OperatorID string `json:"operator_id"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&b); err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "invalid JSON")
			return
		}
		rf, err := d.Service.RetryRefund(r.Context(), v, b.OperatorID)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, refundJSON(&rf))
	}))
	// DRIFT-26: an operator made the bank transfer for a refund the provider
	// cannot make; records it (refund SUCCEEDED, intent REFUNDED, one event).
	mux.Handle("POST /internal/v1/refunds/{id}/manual-settle", requireKey(d.InternalKey, func(w http.ResponseWriter, r *http.Request) {
		v, ok := id(w, r)
		if !ok {
			return
		}
		var b struct {
			OperatorID    string `json:"operator_id"`
			BankReference string `json:"bank_reference"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&b); err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "invalid JSON")
			return
		}
		it, err := d.Service.SettleRefundManually(r.Context(), v, b.OperatorID, b.BankReference)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, intentJSON(it))
	}))
	mux.Handle("GET /internal/v1/outbox/dead-letters", requireKey(d.InternalKey, func(w http.ResponseWriter, r *http.Request) {
		list, err := d.Store.DeadLetters(r.Context(), 100)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"items": list})
	}))
	mux.Handle("POST /internal/v1/outbox/dead-letters/replay", requireKey(d.InternalKey, func(w http.ResponseWriter, r *http.Request) {
		var b struct {
			EventIDs []uuid.UUID `json:"event_ids"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&b); err != nil || len(b.EventIDs) == 0 || len(b.EventIDs) > 500 {
			writeError(w, http.StatusBadRequest, "invalid_input", "event_ids: 1..500 ids")
			return
		}
		n, err := d.Store.ReplayDeadLetters(r.Context(), b.EventIDs)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]int64{"replayed": n})
	}))
	registerVault(mux, d)
	// PayOS webhook (public, behind Traefik): verify the signature, store
	// the notification once, answer 200 at once; the worker applies it.
	mux.HandleFunc("POST /v1/webhooks/payos", func(w http.ResponseWriter, r *http.Request) {
		if d.WebhookKey == "" {
			writeError(w, http.StatusServiceUnavailable, "unavailable", "PayOS is not configured")
			return
		}
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 64<<10))
		if err != nil {
			metrics.WebhookSignatureFailures.WithLabelValues("payos", "too_large").Inc()
			writeError(w, http.StatusRequestEntityTooLarge, "invalid_input", "body too large")
			return
		}
		wh, reason, err := payos.VerifyWebhook(d.WebhookKey, body)
		if err != nil {
			metrics.WebhookSignatureFailures.WithLabelValues("payos", reason).Inc()
			metrics.Webhooks.WithLabelValues("payos", "rejected").Inc()
			// Never the body: only why, and where it came from.
			slog.WarnContext(r.Context(), "payment: webhook signature rejected", "provider", "payos", "reason", reason,
				"client", clientIP(r), "user_agent", clipUA(r.UserAgent()))
			writeError(w, http.StatusUnauthorized, "invalid_signature", "signature does not verify")
			return
		}
		dup, err := d.Service.AcceptWebhook(r.Context(), ports.ProviderEvent{Provider: "payos", EventID: wh.EventID,
			OrderCode: wh.OrderCode, Paid: wh.Paid, AmountMinor: wh.Amount, Payload: wh.Data})
		if err != nil {
			// Not stored: a 5xx makes PayOS deliver it again.
			writeError(w, http.StatusServiceUnavailable, "unavailable", "try again")
			return
		}
		outcome := "accepted"
		if dup {
			outcome = "duplicate"
		}
		metrics.Webhooks.WithLabelValues("payos", outcome).Inc()
		writeJSON(w, http.StatusOK, map[string]any{"success": true})
	})
	return mux
}

// clientIP is the edge's view of the caller (Traefik sets X-Forwarded-For).
func clientIP(r *http.Request) string {
	if f := r.Header.Get("X-Forwarded-For"); f != "" {
		ip, _, _ := strings.Cut(f, ",")
		return strings.TrimSpace(ip)
	}
	return r.RemoteAddr
}

func clipUA(s string) string {
	if len(s) > 80 {
		return s[:80]
	}
	return s
}
