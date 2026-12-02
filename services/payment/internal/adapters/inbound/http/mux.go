// Package httpapi is the Payment Service HTTP adapter (GL-ADR-053). Every
// business route is internal (owner services with this service's internal
// key); nothing is routed from the edge.
package httpapi

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	app "github.com/devcldkai229/glitch/services/payment/internal/application/intents"
	"github.com/devcldkai229/glitch/services/payment/internal/domain/payment"
	"github.com/devcldkai229/glitch/services/payment/internal/ports"
)

// Deps are the handler's dependencies.
type Deps struct {
	Service     *app.Service
	DB          *pgxpool.Pool
	InternalKey string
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

func intentJSON(i ports.Intent) map[string]any {
	out := map[string]any{"id": i.ID, "owner": i.Owner, "owner_ref": i.OwnerRef, "payer_id": i.Payer, "amount_minor": i.AmountMinor,
		"currency": i.Currency, "method": i.Method, "state": i.State, "checkout_url": nil, "card_brand": nil, "card_last4": nil,
		"failure_code": nil, "created_at": i.CreatedAt.UTC().Format(time.RFC3339Nano), "version": i.Version}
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
	return out
}

// NewMux registers health and the internal intent routes.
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
			ReturnURL   string    `json:"return_url"`
			Card        *struct {
				Number, CVC, Name, Expiry string
			} `json:"card"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&b); err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "invalid JSON")
			return
		}
		in := app.CreateInput{Owner: b.Owner, OwnerRef: b.OwnerRef, Payer: b.PayerID, AmountMinor: b.AmountMinor,
			Method: b.Method, Description: b.Description, ReturnURL: b.ReturnURL}
		if b.Card != nil {
			in.Card = payment.CardInput{Number: b.Card.Number, CVC: b.Card.CVC, Name: b.Card.Name, Expiry: b.Card.Expiry}
		}
		it, created, err := d.Service.Create(r.Context(), in)
		if err != nil {
			fail(w, err)
			return
		}
		status := http.StatusOK
		if created {
			status = http.StatusCreated
		}
		writeJSON(w, status, intentJSON(it))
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
	mux.Handle("POST /internal/v1/intents/{id}/refund", requireKey(d.InternalKey, func(w http.ResponseWriter, r *http.Request) {
		v, ok := id(w, r)
		if !ok {
			return
		}
		it, err := d.Service.Refund(r.Context(), v)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, intentJSON(it))
	}))
	return mux
}
