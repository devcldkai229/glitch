package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/devcldkai229/glitch/services/subscription/internal/application/payments"
	"github.com/devcldkai229/glitch/services/subscription/internal/ports"
	"github.com/google/uuid"
)

// Payment routes (GL-ADR-028). Card numbers and CVCs are read from the
// request body once and never logged, echoed or stored.

func cardJSON(m ports.PaymentMethod) map[string]any {
	return map[string]any{
		"id": m.ID.String(), "brand": m.Brand, "last4": m.Last4, "exp_month": m.ExpMonth, "exp_year": m.ExpYear,
		"holder_name": m.Holder, "is_default": m.IsDefault, "created_at": ts(m.CreatedAt),
	}
}

func paymentJSON(a ports.PaymentAttempt) map[string]any {
	out := map[string]any{
		"id": a.ID.String(), "invoice_id": a.InvoiceID.String(), "provider": a.Provider, "status": a.Status,
		"refund_reason": nilIfEmpty(a.RefundReason),
		"amount_minor":  a.AmountMinor, "currency": a.Currency, "order_code": a.OrderCode,
		"created_at": ts(a.CreatedAt), "settled_at": tsPtr(a.SettledAt), "expires_at": tsPtr(a.ExpiresAt),
	}
	if a.CheckoutURL != "" {
		out["checkout_url"] = a.CheckoutURL
	}
	if a.QRCode != "" {
		out["qr_code"] = a.QRCode
	}
	if a.FailureCode != "" {
		out["failure_code"] = a.FailureCode
	}
	return out
}

func nilIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func paymentPrincipal(w http.ResponseWriter, r *http.Request) (payments.Principal, bool) {
	p, ok := principal(w, r)
	return payments.Principal{Issuer: p.Issuer, Subject: p.Subject}, ok
}

func writePaymentError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, payments.ErrCardNumber):
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"error": "CARD_INVALID", "field": "number", "message": "card number is invalid"})
	case errors.Is(err, payments.ErrCardExpiry):
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"error": "CARD_INVALID", "field": "expiry", "message": "card is expired"})
	case errors.Is(err, payments.ErrCardCVC):
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"error": "CARD_INVALID", "field": "cvc", "message": "security code is invalid"})
	case errors.Is(err, payments.ErrCardHolder):
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"error": "CARD_INVALID", "field": "holder_name", "message": "holder name is required"})
	case errors.Is(err, payments.ErrKeyReused):
		writeError(w, http.StatusConflict, "IDEMPOTENCY_CONFLICT", "this Idempotency-Key was used for another payment")
	case errors.Is(err, payments.ErrNotPayable):
		writeError(w, http.StatusConflict, "INVOICE_NOT_PAYABLE", "invoice is not open for payment")
	case errors.Is(err, payments.ErrNoProvider):
		writeError(w, http.StatusServiceUnavailable, "PROVIDER_UNAVAILABLE", "payment method is not configured")
	default:
		writeAppError(w, err)
	}
}

func paymentSubscriberQuery(w http.ResponseWriter, r *http.Request) (payments.Subscriber, bool) {
	id, err := uuid.Parse(r.URL.Query().Get("subscriber_id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_input", "subscriber_id must be a UUID")
		return payments.Subscriber{}, false
	}
	return payments.Subscriber{Type: r.URL.Query().Get("subscriber_type"), ID: id}, true
}

// GET /v1/payment-methods?subscriber_type=&subscriber_id=
func handleListCards(h *payments.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if h == nil {
			unavailable(w)
			return
		}
		p, ok := paymentPrincipal(w, r)
		if !ok {
			return
		}
		s, ok := paymentSubscriberQuery(w, r)
		if !ok {
			return
		}
		cards, err := h.ListCards(r.Context(), p, s)
		if err != nil {
			writePaymentError(w, err)
			return
		}
		items := make([]map[string]any, 0, len(cards))
		for _, c := range cards {
			items = append(items, cardJSON(c))
		}
		writeJSON(w, http.StatusOK, map[string]any{"items": items})
	}
}

// POST /v1/payment-methods {subscriber_type, subscriber_id, number, exp_month, exp_year, cvc, holder_name}
func handleAddCard(h *payments.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if h == nil {
			unavailable(w)
			return
		}
		p, ok := paymentPrincipal(w, r)
		if !ok {
			return
		}
		var body struct {
			SubscriberType string `json:"subscriber_type"`
			SubscriberID   string `json:"subscriber_id"`
			Number         string `json:"number"`
			ExpMonth       int    `json:"exp_month"`
			ExpYear        int    `json:"exp_year"`
			CVC            string `json:"cvc"`
			HolderName     string `json:"holder_name"`
		}
		if !decodeJSON(w, r, &body) {
			return
		}
		sid, err := uuid.Parse(body.SubscriberID)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "subscriber_id must be a UUID")
			return
		}
		m, err := h.AddCard(r.Context(), payments.AddCardInput{
			Principal:  p,
			Subscriber: payments.Subscriber{Type: body.SubscriberType, ID: sid},
			Card:       ports.CardForm{Number: body.Number, ExpMonth: body.ExpMonth, ExpYear: body.ExpYear, CVC: body.CVC, Holder: body.HolderName},
		})
		if err != nil {
			writePaymentError(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, cardJSON(m))
	}
}

// DELETE /v1/payment-methods/{id}
func handleRemoveCard(h *payments.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if h == nil {
			unavailable(w)
			return
		}
		p, ok := paymentPrincipal(w, r)
		if !ok {
			return
		}
		id, err := uuid.Parse(r.PathValue("id"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "id must be a UUID")
			return
		}
		if err := h.RemoveCard(r.Context(), p, id); err != nil {
			writePaymentError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

// POST /v1/payment-methods/{id}/default
func handleDefaultCard(h *payments.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if h == nil {
			unavailable(w)
			return
		}
		p, ok := paymentPrincipal(w, r)
		if !ok {
			return
		}
		id, err := uuid.Parse(r.PathValue("id"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "id must be a UUID")
			return
		}
		if err := h.SetDefaultCard(r.Context(), p, id); err != nil {
			writePaymentError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

// POST /v1/invoices/{id}/checkout {provider, payment_method_id?} + Idempotency-Key
func handleCheckout(h *payments.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if h == nil {
			unavailable(w)
			return
		}
		p, ok := paymentPrincipal(w, r)
		if !ok {
			return
		}
		inv, err := uuid.Parse(r.PathValue("id"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "id must be a UUID")
			return
		}
		key, err := uuid.Parse(r.Header.Get("Idempotency-Key"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "Idempotency-Key header (UUID) is required")
			return
		}
		var body struct {
			Provider        string `json:"provider"`
			PaymentMethodID string `json:"payment_method_id"`
		}
		if !decodeJSON(w, r, &body) {
			return
		}
		in := payments.CheckoutInput{Principal: p, InvoiceID: inv, Provider: body.Provider, IdempotencyKey: key}
		if body.PaymentMethodID != "" {
			id, err := uuid.Parse(body.PaymentMethodID)
			if err != nil {
				writeError(w, http.StatusBadRequest, "invalid_input", "payment_method_id must be a UUID")
				return
			}
			in.PaymentMethodID = &id
		}
		a, err := h.Checkout(r.Context(), in)
		switch {
		case errors.Is(err, payments.ErrDeclined), errors.Is(err, payments.ErrFunds):
			// The attempt exists and is FAILED: 402 with the attempt for the UI.
			out := paymentJSON(a)
			out["error"] = "PAYMENT_DECLINED"
			writeJSON(w, http.StatusPaymentRequired, out)
			return
		case err != nil:
			writePaymentError(w, err)
			return
		}
		status := http.StatusCreated
		if a.Status == "PENDING" && a.CheckoutURL == "" {
			status = http.StatusAccepted // the provider is slow: the client polls GET /v1/payments/{id}
		}
		writeJSON(w, status, paymentJSON(a))
	}
}

// GET /v1/payments/{id}
func handleGetPayment(h *payments.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if h == nil {
			unavailable(w)
			return
		}
		p, ok := paymentPrincipal(w, r)
		if !ok {
			return
		}
		id, err := uuid.Parse(r.PathValue("id"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "id must be a UUID")
			return
		}
		a, err := h.GetPayment(r.Context(), p, id)
		if err != nil {
			writePaymentError(w, err)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, http.StatusOK, paymentJSON(a))
	}
}

// POST /internal/v1/payment-events — the Payment Service's callback
// (GL-ADR-059): a structured CloudEvent; the sagas are idempotent, so a
// repeat is a 204.
func handlePaymentEvent(h *payments.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if h == nil {
			unavailable(w)
			return
		}
		var ev struct {
			Data struct {
				Owner       string    `json:"owner"`
				OwnerRef    string    `json:"owner_ref"`
				IntentID    uuid.UUID `json:"intent_id"`
				State       string    `json:"state"`
				FailureCode string    `json:"failure_code"`
				CardBrand   string    `json:"card_brand"`
				CardLast4   string    `json:"card_last4"`
				Late        bool      `json:"late"`
				Refund      *struct {
					State string `json:"state"`
				} `json:"refund"`
			} `json:"data"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&ev); err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "invalid JSON")
			return
		}
		if ev.Data.Owner != "subscription" {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		it := ports.PaymentIntent{ID: ev.Data.IntentID, State: ev.Data.State, FailureCode: ev.Data.FailureCode,
			CardBrand: ev.Data.CardBrand, CardLast4: ev.Data.CardLast4, Late: ev.Data.Late}
		if ev.Data.Refund != nil {
			it.RefundState = ev.Data.Refund.State
		}
		if err := h.PaymentEvent(r.Context(), ev.Data.OwnerRef, it); err != nil {
			writeError(w, http.StatusServiceUnavailable, "unavailable", "retry") // Payment retries
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}
