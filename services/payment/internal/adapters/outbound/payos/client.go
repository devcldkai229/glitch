// Package payos is the Payment Service's PayOS payment-link adapter
// (GL-ADR-053; moved from Commerce, GL-ADR-043): create a link (POST /v2/payment-requests) and read its
// status (GET /v2/payment-requests/{orderCode}). The request signature is
// HMAC-SHA256 under the merchant checksum key, the same rule the local mock
// (services/subscription/cmd/payos-mock) checks. Payment trusts a payment
// only after reading its status from PayOS with the merchant keys.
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
	"strconv"
	"strings"
	"time"

	"github.com/devcldkai229/glitch/services/payment/internal/ports"
)

// ErrUnavailable: PayOS could not answer.
var ErrUnavailable = errors.New("payos: unavailable")

// Config is the merchant channel.
type Config struct {
	BaseURL     string
	ClientID    string
	APIKey      string
	ChecksumKey string
	HTTP        *http.Client
}

// Client implements ports.PaymentLinks.
type Client struct{ cfg Config }

var _ ports.PaymentLinks = (*Client)(nil)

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

func sign(key, msg string) string {
	m := hmac.New(sha256.New, []byte(key))
	m.Write([]byte(msg))
	return hex.EncodeToString(m.Sum(nil))
}

// CreateLink implements ports.PaymentLinks.
func (c *Client) CreateLink(ctx context.Context, orderCode, amount int64, description, returnURL, cancelURL string, expires time.Time) (string, error) {
	data := fmt.Sprintf("amount=%d&cancelUrl=%s&description=%s&orderCode=%d&returnUrl=%s", amount, cancelURL, description, orderCode, returnURL)
	body := map[string]any{
		"orderCode": orderCode, "amount": amount, "description": description, "cancelUrl": cancelURL, "returnUrl": returnURL,
		"expiredAt": expires.Unix(), "signature": sign(c.cfg.ChecksumKey, data),
	}
	var out struct {
		Code string `json:"code"`
		Data *struct {
			CheckoutURL string `json:"checkoutUrl"`
		} `json:"data"`
	}
	if err := c.do(ctx, http.MethodPost, "/v2/payment-requests", body, &out); err != nil {
		return "", err
	}
	if out.Code != "00" || out.Data == nil || out.Data.CheckoutURL == "" {
		return "", fmt.Errorf("%w: code %s", ErrUnavailable, out.Code)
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
	if err := c.do(ctx, http.MethodGet, "/v2/payment-requests/"+strconv.FormatInt(orderCode, 10), nil, &out); err != nil {
		return "", err
	}
	if out.Code != "00" || out.Data == nil {
		return "", fmt.Errorf("%w: code %s", ErrUnavailable, out.Code)
	}
	return out.Data.Status, nil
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
