// Package payos is the PayOS payment-link adapter (GL-ADR-028): create a
// link (POST /v2/payment-requests), read its status (GET
// /v2/payment-requests/{orderCode}) and verify webhooks. Requests and
// webhooks are signed with HMAC-SHA256 under the merchant checksum key. The
// same code drives the local mock (cmd/payos-mock), so both sides agree on
// the signature rules.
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
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/devcldkai229/glitch/services/subscription/internal/ports"
)

// ErrSignature: a webhook or response signature does not verify.
var ErrSignature = errors.New("payos: bad signature")

// ErrUnavailable: PayOS could not answer.
var ErrUnavailable = errors.New("payos: unavailable")

// Config is the merchant channel.
type Config struct {
	BaseURL     string // https://api-merchant.payos.vn, or the local mock
	ClientID    string
	APIKey      string
	ChecksumKey string
	HTTP        *http.Client
}

// Client implements ports.PaymentLinks.
type Client struct{ cfg Config }

// New validates cfg.
func New(cfg Config) (*Client, error) {
	if cfg.BaseURL == "" || cfg.ClientID == "" || cfg.APIKey == "" || len(cfg.ChecksumKey) < 16 {
		return nil, errors.New("payos: PAYOS_BASE_URL, PAYOS_CLIENT_ID, PAYOS_API_KEY and PAYOS_CHECKSUM_KEY are required")
	}
	cfg.BaseURL = strings.TrimRight(cfg.BaseURL, "/")
	if cfg.HTTP == nil {
		cfg.HTTP = &http.Client{Timeout: 10 * time.Second}
	}
	return &Client{cfg: cfg}, nil
}

var _ ports.PaymentLinks = (*Client)(nil)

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

// CreateLink implements ports.PaymentLinks.
func (c *Client) CreateLink(ctx context.Context, in ports.LinkRequest) (ports.Link, error) {
	body := map[string]any{
		"orderCode": in.OrderCode, "amount": in.Amount, "description": in.Description,
		"cancelUrl": in.CancelURL, "returnUrl": in.ReturnURL,
		"expiredAt": in.ExpiresAt.Unix(),
		"signature": Sign(c.cfg.ChecksumKey, RequestSignatureData(in.Amount, in.CancelURL, in.Description, in.OrderCode, in.ReturnURL)),
	}
	var out struct {
		Code string `json:"code"`
		Desc string `json:"desc"`
		Data *struct {
			CheckoutURL   string `json:"checkoutUrl"`
			QRCode        string `json:"qrCode"`
			PaymentLinkID string `json:"paymentLinkId"`
		} `json:"data"`
	}
	if err := c.do(ctx, http.MethodPost, "/v2/payment-requests", body, &out); err != nil {
		return ports.Link{}, err
	}
	if out.Code != "00" || out.Data == nil {
		return ports.Link{}, fmt.Errorf("%w: code %s", ErrUnavailable, out.Code)
	}
	return ports.Link{CheckoutURL: out.Data.CheckoutURL, QRCode: out.Data.QRCode, ProviderRef: out.Data.PaymentLinkID}, nil
}

// GetLink implements ports.PaymentLinks (PAID, PENDING, CANCELLED, EXPIRED, …).
func (c *Client) GetLink(ctx context.Context, orderCode int64) (string, error) {
	var out struct {
		Code string `json:"code"`
		Data *struct {
			Status string `json:"status"`
		} `json:"data"`
	}
	if err := c.do(ctx, http.MethodGet, "/v2/payment-requests/"+strconv.FormatInt(orderCode, 10), nil, &out); err != nil {
		return "", err
	}
	if out.Code != "00" || out.Data == nil {
		return "", fmt.Errorf("%w: code %s", ErrUnavailable, out.Code)
	}
	return out.Data.Status, nil
}

// VerifyWebhook implements ports.PaymentLinks: the signature over data must
// match; only then are orderCode and the payment code trusted.
func (c *Client) VerifyWebhook(body []byte) (ports.WebhookEvent, error) {
	return VerifyWebhook(c.cfg.ChecksumKey, body)
}

// VerifyWebhook checks a webhook body against key.
func VerifyWebhook(key string, body []byte) (ports.WebhookEvent, error) {
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.UseNumber()
	var w struct {
		Code      string         `json:"code"`
		Success   bool           `json:"success"`
		Data      map[string]any `json:"data"`
		Signature string         `json:"signature"`
	}
	if err := dec.Decode(&w); err != nil || w.Data == nil || w.Signature == "" {
		return ports.WebhookEvent{}, ErrSignature
	}
	want := Sign(key, DataSignatureData(w.Data))
	if !hmac.Equal([]byte(want), []byte(strings.ToLower(w.Signature))) {
		return ports.WebhookEvent{}, ErrSignature
	}
	n, ok := w.Data["orderCode"].(json.Number)
	if !ok {
		return ports.WebhookEvent{}, ErrSignature
	}
	orderCode, err := n.Int64()
	if err != nil {
		return ports.WebhookEvent{}, ErrSignature
	}
	var amount int64
	if a, ok := w.Data["amount"].(json.Number); ok {
		amount, _ = a.Int64()
	}
	code, _ := w.Data["code"].(string)
	return ports.WebhookEvent{OrderCode: orderCode, Amount: amount, Paid: w.Code == "00" && code == "00"}, nil
}

func (c *Client) do(ctx context.Context, method, path string, body any, out any) error {
	var r io.Reader = http.NoBody
	if body != nil {
		b, _ := json.Marshal(body)
		r = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.cfg.BaseURL+path, r)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-client-id", c.cfg.ClientID)
	req.Header.Set("x-api-key", c.cfg.APIKey)
	resp, err := c.cfg.HTTP.Do(req)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		return fmt.Errorf("%w: status %d", ErrUnavailable, resp.StatusCode)
	}
	return json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(out)
}
