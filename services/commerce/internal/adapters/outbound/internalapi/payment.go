package internalapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/devcldkai229/glitch/libs/go/platform/obs"
	"github.com/devcldkai229/glitch/services/commerce/internal/ports"
)

// Payment implements ports.Payments over the Payment Service internal API
// (GL-ADR-053), behind its circuit breaker. Every call is idempotent on the
// order id (owner_ref), so a retry never charges twice.
type Payment struct{ c client }

var _ ports.Payments = (*Payment)(nil)

// NewPayment builds the Payment Service client.
func NewPayment(base, key string) *Payment {
	c := newClient("payment", base, key)
	c.http = obs.Client(8 * time.Second) // PayOS link creation sits behind it
	return &Payment{c: c}
}

type intentWire struct {
	ID          uuid.UUID  `json:"id"`
	State       string     `json:"state"`
	CheckoutURL *string    `json:"checkout_url"`
	CardBrand   *string    `json:"card_brand"`
	CardLast4   *string    `json:"card_last4"`
	FailureCode *string    `json:"failure_code"`
	ExpiresAt   *time.Time `json:"expires_at"`
	ProviderRef *int64     `json:"provider_ref"`
	Late        bool       `json:"late"`
	Refund      *struct {
		State string `json:"state"`
	} `json:"refund"`
}

func (w intentWire) intent() ports.PaymentIntent {
	s := func(p *string) string {
		if p == nil {
			return ""
		}
		return *p
	}
	it := ports.PaymentIntent{ID: w.ID, State: w.State, CheckoutURL: s(w.CheckoutURL), CardBrand: s(w.CardBrand),
		CardLast4: s(w.CardLast4), FailureCode: s(w.FailureCode), ExpiresAt: w.ExpiresAt, ProviderRef: w.ProviderRef, Late: w.Late}
	if w.Refund != nil {
		it.RefundState = w.Refund.State
	}
	return it
}

// call posts (body != nil) or gets one intent route through the breaker.
func (p *Payment) call(ctx context.Context, method, path string, body any) (ports.PaymentIntent, error) {
	return p.callKey(ctx, method, path, body, "")
}

func (p *Payment) callKey(ctx context.Context, method, path string, body any, idem string) (ports.PaymentIntent, error) {
	if p.c.base == "" || p.c.key == "" {
		return ports.PaymentIntent{}, ports.ErrUnavailable
	}
	var out intentWire
	err := p.c.breaker.Do(ctx, func(ctx context.Context) error {
		var rd io.Reader
		if body != nil {
			raw, err := json.Marshal(body)
			if err != nil {
				return obs.Benign(err)
			}
			rd = bytes.NewReader(raw)
		}
		req, err := http.NewRequestWithContext(ctx, method, p.c.base+path, rd)
		if err != nil {
			return obs.Benign(err)
		}
		req.Header.Set("X-Glitch-Internal-Key", p.c.key)
		req.Header.Set("Content-Type", "application/json")
		if idem != "" {
			req.Header.Set("Idempotency-Key", idem)
		}
		resp, err := p.c.http.Do(req)
		if err != nil {
			return fmt.Errorf("%w: %v", ports.ErrUnavailable, err)
		}
		defer resp.Body.Close()
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		switch {
		case resp.StatusCode == http.StatusNotFound:
			return obs.Benign(ports.ErrNotFound)
		case resp.StatusCode == http.StatusServiceUnavailable && bytes.Contains(raw, []byte(`"payos_off"`)):
			return obs.Benign(ports.ErrPayOSOff)
		case resp.StatusCode == http.StatusBadRequest || resp.StatusCode == http.StatusConflict:
			return obs.Benign(fmt.Errorf("%w: payment answered %d", ports.ErrConflict, resp.StatusCode))
		case resp.StatusCode/100 != 2:
			return fmt.Errorf("%w: status %d", ports.ErrUnavailable, resp.StatusCode)
		}
		if err := json.Unmarshal(raw, &out); err != nil {
			return fmt.Errorf("%w: decode", ports.ErrUnavailable)
		}
		return nil
	})
	if errors.Is(err, obs.ErrOpen) {
		return ports.PaymentIntent{}, fmt.Errorf("%w: %v", ports.ErrUnavailable, err)
	}
	return out.intent(), err
}

// CreateIntent implements ports.Payments.
func (p *Payment) CreateIntent(ctx context.Context, r ports.PaymentRequest) (ports.PaymentIntent, error) {
	body := map[string]any{"owner": "commerce", "owner_ref": r.OrderID.String(), "payer_id": r.Payer, "amount_minor": r.AmountVND,
		"method": r.Method, "description": r.Description, "purpose": r.Purpose, "return_url": r.ReturnURL}
	if r.Card != nil {
		body["card"] = map[string]string{"number": r.Card.Number, "cvc": r.Card.CVC, "name": r.Card.Name, "expiry": r.Card.Expiry}
	}
	return p.call(ctx, http.MethodPost, "/internal/v1/intents", body)
}

// GetIntent implements ports.Payments.
func (p *Payment) GetIntent(ctx context.Context, id uuid.UUID, refresh bool) (ports.PaymentIntent, error) {
	path := "/internal/v1/intents/" + id.String()
	if refresh {
		path += "?refresh=1"
	}
	return p.call(ctx, http.MethodGet, path, nil)
}

// CancelIntent implements ports.Payments.
func (p *Payment) CancelIntent(ctx context.Context, id uuid.UUID) (ports.PaymentIntent, error) {
	return p.call(ctx, http.MethodPost, "/internal/v1/intents/"+id.String()+"/cancel", map[string]any{})
}

// RefundIntent implements ports.Payments (GL-ADR-058).
func (p *Payment) RefundIntent(ctx context.Context, id uuid.UUID, idem, reason string) (ports.PaymentIntent, error) {
	return p.callKey(ctx, http.MethodPost, "/internal/v1/intents/"+id.String()+"/refunds",
		map[string]any{"reason": reason, "requested_by": "owner:commerce"}, idem)
}

// FindIntent implements ports.Payments.
func (p *Payment) FindIntent(ctx context.Context, order uuid.UUID) (ports.PaymentIntent, error) {
	return p.call(ctx, http.MethodGet, "/internal/v1/intents?owner=commerce&owner_ref="+order.String(), nil)
}
