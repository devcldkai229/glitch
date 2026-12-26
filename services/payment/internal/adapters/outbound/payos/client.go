// Package payos is the Payment Service's PayOS adapter (GL-ADR-053, 058):
// create a link (POST /v2/payment-requests), read its status (GET
// /v2/payment-requests/{orderCode}), cancel it (POST …/{orderCode}/cancel),
// verify webhooks, and — on the local mock only — refund. Request
// signatures are HMAC-SHA256 under the merchant checksum key.
//
// Fault tolerance: every call has a 5 s timeout; reads are retried twice
// with jitter; all calls go through a circuit breaker; every call is
// recorded (payment.provider_calls, sanitised) and counted. A create that
// times out is ErrUnknownOutcome (the link may exist), never "failed".
package payos

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"net"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/devcldkai229/glitch/libs/go/platform/obs"
	"github.com/devcldkai229/glitch/services/payment/internal/metrics"
	"github.com/devcldkai229/glitch/services/payment/internal/ports"
)

// ErrSignature: a webhook whose signature does not verify.
var ErrSignature = errors.New("payos: webhook signature does not verify")

// Call is one recorded provider call (no card data, no signature, no key).
type Call struct {
	Op         string
	OrderCode  *int64
	HTTPStatus int
	Latency    time.Duration
	Outcome    string // OK, REJECTED, ERROR, TIMEOUT
	Detail     string // PayOS code or a short error class
}

// CallLog stores calls (payment.provider_calls); best effort.
type CallLog interface {
	RecordCall(ctx context.Context, provider string, c Call)
}

// Config is the merchant channel.
type Config struct {
	BaseURL     string
	ClientID    string
	APIKey      string
	ChecksumKey string
	HTTP        *http.Client // default: 5 s timeout with trace propagation
	Log         CallLog      // optional
	Retries     int          // read retries (default 2)
}

// Client implements ports.PaymentLinks and ports.Refunder (PayOS part).
type Client struct {
	cfg     Config
	breaker *obs.Breaker
}

var _ ports.PaymentLinks = (*Client)(nil)

// New validates cfg.
func New(cfg Config) (*Client, error) {
	if cfg.BaseURL == "" || cfg.ClientID == "" || cfg.APIKey == "" || len(cfg.ChecksumKey) < 16 {
		return nil, errors.New("payos: PAYOS_BASE_URL, PAYOS_CLIENT_ID, PAYOS_API_KEY and PAYOS_CHECKSUM_KEY are required")
	}
	cfg.BaseURL = strings.TrimRight(cfg.BaseURL, "/")
	if cfg.HTTP == nil {
		cfg.HTTP = obs.Client(5 * time.Second)
	}
	if cfg.Retries == 0 {
		cfg.Retries = 2
	}
	return &Client{cfg: cfg, breaker: obs.NewBreaker("payment", "payos")}, nil
}

// ChecksumKey is the webhook verification key.
func (c *Client) ChecksumKey() string { return c.cfg.ChecksumKey }

// Sign is HMAC-SHA256(key, msg) as lowercase hex.
func Sign(key, msg string) string {
	m := hmac.New(sha256.New, []byte(key))
	m.Write([]byte(msg))
	return hex.EncodeToString(m.Sum(nil))
}

// RequestSignatureData is the fixed field order PayOS signs for a link.
func RequestSignatureData(amount int64, cancelURL, description string, orderCode int64, returnURL string) string {
	return fmt.Sprintf("amount=%d&cancelUrl=%s&description=%s&orderCode=%d&returnUrl=%s",
		amount, cancelURL, description, orderCode, returnURL)
}

// DataSignatureData signs every key of a webhook/response data object,
// sorted, as key=value joined by '&' (null → empty, nested → JSON).
func DataSignatureData(data map[string]any) string {
	keys := make([]string, 0, len(data))
	for k := range data {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, k+"="+valueString(data[k]))
	}
	return strings.Join(parts, "&")
}

func valueString(v any) string {
	switch t := v.(type) {
	case nil:
		return ""
	case string:
		if t == "null" || t == "undefined" {
			return ""
		}
		return t
	case json.Number:
		return t.String()
	case float64:
		return strconv.FormatFloat(t, 'f', -1, 64)
	case bool:
		return strconv.FormatBool(t)
	default:
		b, _ := json.Marshal(t)
		return string(b)
	}
}

// Webhook is a verified PayOS notification.
type Webhook struct {
	EventID   string // reference (bank transaction) or paymentLinkId + code
	OrderCode int64
	Amount    int64
	Paid      bool
	Data      json.RawMessage // the signed data object (stored in the inbox)
}

// VerifyWebhook checks a webhook body against key: the signature over data
// must match (constant time); only then are its fields trusted. reason is a
// short label for the metric when it does not verify.
func VerifyWebhook(key string, body []byte) (w Webhook, reason string, err error) {
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.UseNumber()
	var in struct {
		Code      string         `json:"code"`
		Data      map[string]any `json:"data"`
		Signature string         `json:"signature"`
	}
	if err := dec.Decode(&in); err != nil || in.Data == nil {
		return Webhook{}, "malformed", ErrSignature
	}
	if in.Signature == "" {
		return Webhook{}, "missing", ErrSignature
	}
	want := Sign(key, DataSignatureData(in.Data))
	if !hmac.Equal([]byte(want), []byte(strings.ToLower(in.Signature))) {
		return Webhook{}, "mismatch", ErrSignature
	}
	n, ok := in.Data["orderCode"].(json.Number)
	if !ok {
		return Webhook{}, "malformed", ErrSignature
	}
	code, err := n.Int64()
	if err != nil {
		return Webhook{}, "malformed", ErrSignature
	}
	var amount int64
	if a, ok := in.Data["amount"].(json.Number); ok {
		amount, _ = a.Int64()
	}
	dataCode, _ := in.Data["code"].(string)
	ref, _ := in.Data["reference"].(string)
	link, _ := in.Data["paymentLinkId"].(string)
	id := ref
	if id == "" {
		id = link + ":" + dataCode
	}
	raw, _ := json.Marshal(in.Data)
	return Webhook{EventID: id, OrderCode: code, Amount: amount, Paid: in.Code == "00" && dataCode == "00", Data: raw}, "", nil
}

// CreateLink implements ports.PaymentLinks (never retried here). Only an
// open breaker (no call made) or a PayOS refusal is a definite failure;
// a timeout, a transport error or a 5xx may have created the link, so it is
// an unknown outcome the reconciler resolves by order code.
func (c *Client) CreateLink(ctx context.Context, orderCode, amount int64, description, returnURL, cancelURL string, expires time.Time) (string, error) {
	body := map[string]any{
		"orderCode": orderCode, "amount": amount, "description": description, "cancelUrl": cancelURL, "returnUrl": returnURL,
		"expiredAt": expires.Unix(), "signature": Sign(c.cfg.ChecksumKey, RequestSignatureData(amount, cancelURL, description, orderCode, returnURL)),
	}
	var out struct {
		Code string `json:"code"`
		Data *struct {
			CheckoutURL string `json:"checkoutUrl"`
		} `json:"data"`
	}
	err := c.call(ctx, "create_link", &orderCode, http.MethodPost, "/v2/payment-requests", body, &out, false)
	switch {
	case errors.Is(err, obs.ErrOpen):
		return "", ports.ErrUnavailable
	case err != nil:
		return "", ports.ErrUnknownOutcome
	case out.Code == "231":
		// Already exists: an earlier call that we lost succeeded.
		return "", ports.ErrUnknownOutcome
	case out.Code != "00" || out.Data == nil || out.Data.CheckoutURL == "":
		return "", fmt.Errorf("%w: code %s", ports.ErrUnavailable, out.Code)
	}
	return out.Data.CheckoutURL, nil
}

// LinkStatus implements ports.PaymentLinks.
func (c *Client) LinkStatus(ctx context.Context, orderCode int64) (string, error) {
	var out struct {
		Code string `json:"code"`
		Data *struct {
			Status string `json:"status"`
		} `json:"data"`
	}
	if err := c.call(ctx, "link_status", &orderCode, http.MethodGet, "/v2/payment-requests/"+strconv.FormatInt(orderCode, 10), nil, &out, true); err != nil {
		return "", ports.ErrUnavailable
	}
	switch {
	case out.Code == "101":
		return "", ports.ErrLinkNotFound
	case out.Code != "00" || out.Data == nil:
		return "", fmt.Errorf("%w: code %s", ports.ErrUnavailable, out.Code)
	}
	return out.Data.Status, nil
}

// CancelLink implements ports.PaymentLinks.
func (c *Client) CancelLink(ctx context.Context, orderCode int64, reason string) error {
	var out struct {
		Code string `json:"code"`
	}
	path := "/v2/payment-requests/" + strconv.FormatInt(orderCode, 10) + "/cancel"
	if err := c.call(ctx, "cancel_link", &orderCode, http.MethodPost, path, map[string]string{"cancellationReason": reason}, &out, true); err != nil {
		return ports.ErrUnavailable
	}
	switch out.Code {
	case "00":
		return nil
	case "101":
		return ports.ErrLinkNotFound
	}
	return fmt.Errorf("%w: code %s", ports.ErrUnavailable, out.Code)
}

// Refund returns a paid link's money. PayOS has no public refund API: only
// the local mock answers this route (GL-ADR-058); idempotent on refundID.
func (c *Client) Refund(ctx context.Context, orderCode int64, refundID uuid.UUID, amount int64) (string, error) {
	var out struct {
		Code string `json:"code"`
		Data *struct {
			RefundID string `json:"refundId"`
		} `json:"data"`
	}
	path := "/v2/payment-requests/" + strconv.FormatInt(orderCode, 10) + "/refunds"
	body := map[string]any{"refundId": refundID.String(), "amount": amount}
	if err := c.call(ctx, "refund", &orderCode, http.MethodPost, path, body, &out, true); err != nil {
		return "", ports.ErrUnavailable
	}
	if out.Code != "00" || out.Data == nil {
		return "", fmt.Errorf("%w: code %s", ports.ErrUnavailable, out.Code)
	}
	return out.Data.RefundID, nil
}

var errTimeout = errors.New("payos: timeout")

// call runs one request through the breaker; idempotent calls are retried
// on transport errors and 5xx (not on an answer with a PayOS code).
func (c *Client) call(ctx context.Context, op string, orderCode *int64, method, path string, body, out any, idempotent bool) error {
	tries := 1
	if idempotent {
		tries += c.cfg.Retries
	}
	var err error
	for i := 0; i < tries; i++ {
		if i > 0 {
			d := time.Duration(150*(1<<(i-1))) * time.Millisecond
			d = time.Duration(float64(d) * (0.8 + rand.Float64()*0.4))
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(d):
			}
		}
		err = c.breaker.Do(ctx, func(ctx context.Context) error { return c.once(ctx, op, orderCode, method, path, body, out) })
		if err == nil || errors.Is(err, obs.ErrOpen) {
			break
		}
	}
	if errors.Is(err, obs.ErrOpen) {
		metrics.Call("payos", op, "REJECTED", 0)
		c.record(ctx, Call{Op: op, OrderCode: orderCode, Outcome: "REJECTED", Detail: "circuit_open"})
	}
	return err
}

func (c *Client) once(ctx context.Context, op string, orderCode *int64, method, path string, body, out any) error {
	var r io.Reader = http.NoBody
	if body != nil {
		b, _ := json.Marshal(body)
		r = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.cfg.BaseURL+path, r)
	if err != nil {
		return obs.Benign(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-client-id", c.cfg.ClientID)
	req.Header.Set("x-api-key", c.cfg.APIKey)
	start := time.Now()
	resp, err := c.cfg.HTTP.Do(req)
	lat := time.Since(start)
	if err != nil {
		outcome, detail := "ERROR", "transport"
		var ne net.Error
		if errors.As(err, &ne) && ne.Timeout() || errors.Is(err, context.DeadlineExceeded) {
			outcome, detail, err = "TIMEOUT", "timeout", errTimeout
		}
		metrics.Call("payos", op, outcome, lat)
		c.record(ctx, Call{Op: op, OrderCode: orderCode, Latency: lat, Outcome: outcome, Detail: detail})
		return err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode/100 != 2 {
		metrics.Call("payos", op, "ERROR", lat)
		c.record(ctx, Call{Op: op, OrderCode: orderCode, HTTPStatus: resp.StatusCode, Latency: lat, Outcome: "ERROR", Detail: "http_" + strconv.Itoa(resp.StatusCode)})
		return fmt.Errorf("payos: status %d", resp.StatusCode)
	}
	if err := json.Unmarshal(raw, out); err != nil {
		metrics.Call("payos", op, "ERROR", lat)
		c.record(ctx, Call{Op: op, OrderCode: orderCode, HTTPStatus: resp.StatusCode, Latency: lat, Outcome: "ERROR", Detail: "decode"})
		return fmt.Errorf("payos: decode: %w", err)
	}
	var code struct {
		Code string `json:"code"`
	}
	_ = json.Unmarshal(raw, &code)
	metrics.Call("payos", op, "OK", lat)
	c.record(ctx, Call{Op: op, OrderCode: orderCode, HTTPStatus: resp.StatusCode, Latency: lat, Outcome: "OK", Detail: "code_" + clip(code.Code, 8)})
	return nil
}

func (c *Client) record(ctx context.Context, call Call) {
	if c.cfg.Log != nil {
		c.cfg.Log.RecordCall(context.WithoutCancel(ctx), "payos", call)
	}
}

func clip(s string, n int) string {
	if len(s) > n {
		return s[:n]
	}
	return s
}
