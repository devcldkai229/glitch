// Package paymentclient is Subscription's client of the Payment Service
// internal API (GL-ADR-053, 059): payment intents for invoice attempts and
// the card vault. Every call goes through a circuit breaker with an 8 s
// timeout; intents are idempotent on the attempt id (owner_ref) and refunds
// on their key, so a retry never charges or refunds twice.
package paymentclient

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/devcldkai229/glitch/libs/go/platform/obs"
	"github.com/devcldkai229/glitch/services/subscription/internal/ports"
)

// Client implements ports.Payments.
type Client struct {
	base, secret string
	http         *http.Client
	breaker      *obs.Breaker
}

var _ ports.Payments = (*Client)(nil)

// New builds the client; nil when the Payment Service is not configured.
func New(base, internalKey string) *Client {
	if base == "" || internalKey == "" {
		return nil
	}
	return &Client{base: strings.TrimRight(base, "/"), secret: internalKey, http: obs.Client(8 * time.Second),
		breaker: obs.NewBreaker("subscription", "payment")}
}

type intentWire struct {
	ID          uuid.UUID  `json:"id"`
	State       string     `json:"state"`
	CheckoutURL *string    `json:"checkout_url"`
	FailureCode *string    `json:"failure_code"`
	CardBrand   *string    `json:"card_brand"`
	CardLast4   *string    `json:"card_last4"`
	ExpiresAt   *time.Time `json:"expires_at"`
	Late        bool       `json:"late"`
	Refund      *struct {
		State string `json:"state"`
	} `json:"refund"`
}

func str(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func (w intentWire) intent() ports.PaymentIntent {
	it := ports.PaymentIntent{ID: w.ID, State: w.State, CheckoutURL: str(w.CheckoutURL), FailureCode: str(w.FailureCode),
		CardBrand: str(w.CardBrand), CardLast4: str(w.CardLast4), ExpiresAt: w.ExpiresAt, Late: w.Late}
	if w.Refund != nil {
		it.RefundState = w.Refund.State
	}
	return it
}

type methodWire struct {
	ID         uuid.UUID `json:"id"`
	HolderType string    `json:"holder_type"`
	HolderID   uuid.UUID `json:"holder_id"`
	Brand      string    `json:"brand"`
	Last4      string    `json:"last4"`
	ExpMonth   int       `json:"exp_month"`
	ExpYear    int       `json:"exp_year"`
	HolderName string    `json:"holder_name"`
	IsDefault  bool      `json:"is_default"`
	CreatedAt  time.Time `json:"created_at"`
}

func (w methodWire) method() ports.PaymentMethod {
	return ports.PaymentMethod{ID: w.ID, SubscriberType: w.HolderType, SubscriberID: w.HolderID, Brand: w.Brand, Last4: w.Last4,
		ExpMonth: w.ExpMonth, ExpYear: w.ExpYear, Holder: w.HolderName, IsDefault: w.IsDefault, CreatedAt: w.CreatedAt}
}

// do sends one request through the breaker and decodes a 2xx body into out.
func (c *Client) do(ctx context.Context, method, path string, body any, idem string, out any) error {
	if c == nil {
		return ports.ErrPaymentUnavailable
	}
	err := c.breaker.Do(ctx, func(ctx context.Context) error {
		var rd io.Reader
		if body != nil {
			raw, err := json.Marshal(body)
			if err != nil {
				return obs.Benign(err)
			}
			rd = bytes.NewReader(raw)
		}
		req, err := http.NewRequestWithContext(ctx, method, c.base+path, rd)
		if err != nil {
			return obs.Benign(err)
		}
		req.Header.Set("X-Glitch-Internal-Key", c.secret)
		req.Header.Set("Content-Type", "application/json")
		if idem != "" {
			req.Header.Set("Idempotency-Key", idem)
		}
		resp, err := c.http.Do(req)
		if err != nil {
			return fmt.Errorf("%w: %v", ports.ErrPaymentUnavailable, err)
		}
		defer resp.Body.Close()
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		switch {
		case resp.StatusCode == http.StatusNotFound:
			return obs.Benign(ports.ErrNotFound)
		case resp.StatusCode == http.StatusUnprocessableEntity:
			var e struct {
				Field string `json:"field"`
			}
			_ = json.Unmarshal(raw, &e)
			return obs.Benign(ports.CardFieldError{Field: e.Field})
		case resp.StatusCode == http.StatusBadRequest || resp.StatusCode == http.StatusConflict:
			return obs.Benign(fmt.Errorf("%w: payment answered %d", ports.ErrPaymentConflict, resp.StatusCode))
		case resp.StatusCode/100 != 2:
			return fmt.Errorf("%w: status %d", ports.ErrPaymentUnavailable, resp.StatusCode)
		}
		if out == nil || resp.StatusCode == http.StatusNoContent {
			return nil
		}
		if err := json.Unmarshal(raw, out); err != nil {
			return fmt.Errorf("%w: decode", ports.ErrPaymentUnavailable)
		}
		return nil
	})
	if errors.Is(err, obs.ErrOpen) {
		return fmt.Errorf("%w: %v", ports.ErrPaymentUnavailable, err)
	}
	return err
}

func (c *Client) intent(ctx context.Context, method, path string, body any, idem string) (ports.PaymentIntent, error) {
	var w intentWire
	err := c.do(ctx, method, path, body, idem, &w)
	return w.intent(), err
}

// CreateIntent implements ports.Payments.
func (c *Client) CreateIntent(ctx context.Context, r ports.IntentRequest) (ports.PaymentIntent, error) {
	body := map[string]any{"owner": "subscription", "owner_ref": r.AttemptID.String(), "payer_id": r.Payer, "amount_minor": r.AmountMinor,
		"method": r.Method, "description": r.Description, "purpose": "SUBSCRIPTION", "return_url": r.ReturnURL}
	if r.PaymentMethodID != nil {
		body["payment_method_id"], body["holder_type"], body["holder_id"] = r.PaymentMethodID, r.HolderType, r.HolderID
	}
	return c.intent(ctx, http.MethodPost, "/internal/v1/intents", body, "")
}

// GetIntent implements ports.Payments.
func (c *Client) GetIntent(ctx context.Context, id uuid.UUID, refresh bool) (ports.PaymentIntent, error) {
	path := "/internal/v1/intents/" + id.String()
	if refresh {
		path += "?refresh=1"
	}
	return c.intent(ctx, http.MethodGet, path, nil, "")
}

// CancelIntent implements ports.Payments.
func (c *Client) CancelIntent(ctx context.Context, id uuid.UUID) (ports.PaymentIntent, error) {
	return c.intent(ctx, http.MethodPost, "/internal/v1/intents/"+id.String()+"/cancel", map[string]any{}, "")
}

// RefundIntent implements ports.Payments.
func (c *Client) RefundIntent(ctx context.Context, id uuid.UUID, idem, reason string) (ports.PaymentIntent, error) {
	return c.intent(ctx, http.MethodPost, "/internal/v1/intents/"+id.String()+"/refunds",
		map[string]any{"reason": reason, "requested_by": "owner:subscription"}, idem)
}

// FindIntent implements ports.Payments.
func (c *Client) FindIntent(ctx context.Context, attempt uuid.UUID) (ports.PaymentIntent, error) {
	return c.intent(ctx, http.MethodGet, "/internal/v1/intents?owner=subscription&owner_ref="+attempt.String(), nil, "")
}

// ListMethods implements ports.Payments.
func (c *Client) ListMethods(ctx context.Context, subscriberType string, subscriberID uuid.UUID) ([]ports.PaymentMethod, error) {
	var w struct {
		Items []methodWire `json:"items"`
	}
	q := url.Values{"holder_type": {subscriberType}, "holder_id": {subscriberID.String()}}
	if err := c.do(ctx, http.MethodGet, "/internal/v1/payment-methods?"+q.Encode(), nil, "", &w); err != nil {
		return nil, err
	}
	out := make([]ports.PaymentMethod, 0, len(w.Items))
	for _, m := range w.Items {
		out = append(out, m.method())
	}
	return out, nil
}

// AddMethod implements ports.Payments.
func (c *Client) AddMethod(ctx context.Context, subscriberType string, subscriberID uuid.UUID, f ports.CardForm) (ports.PaymentMethod, error) {
	var w methodWire
	err := c.do(ctx, http.MethodPost, "/internal/v1/payment-methods", map[string]any{"holder_type": subscriberType, "holder_id": subscriberID,
		"number": f.Number, "exp_month": f.ExpMonth, "exp_year": f.ExpYear, "cvc": f.CVC, "holder_name": f.Holder}, "", &w)
	return w.method(), err
}

// GetMethod implements ports.Payments.
func (c *Client) GetMethod(ctx context.Context, id uuid.UUID) (ports.PaymentMethod, error) {
	var w methodWire
	err := c.do(ctx, http.MethodGet, "/internal/v1/payment-methods/"+id.String(), nil, "", &w)
	return w.method(), err
}

// RemoveMethod implements ports.Payments.
func (c *Client) RemoveMethod(ctx context.Context, id uuid.UUID) error {
	return c.do(ctx, http.MethodDelete, "/internal/v1/payment-methods/"+id.String(), nil, "", nil)
}

// SetDefaultMethod implements ports.Payments.
func (c *Client) SetDefaultMethod(ctx context.Context, id uuid.UUID) error {
	return c.do(ctx, http.MethodPost, "/internal/v1/payment-methods/"+id.String()+"/default", map[string]any{}, "", nil)
}

// EraseHolder implements ports.Payments.
func (c *Client) EraseHolder(ctx context.Context, subscriberType string, subscriberID uuid.UUID) error {
	return c.do(ctx, http.MethodPost, "/internal/v1/holders/"+url.PathEscape(subscriberType)+"/"+subscriberID.String()+"/erase", map[string]any{}, "", nil)
}
