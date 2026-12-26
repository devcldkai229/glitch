package resendmail

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/devcldkai229/glitch/services/identity/internal/adapters/outbound/mailtext"
)

const apiURL = "https://api.resend.com/emails"

// Client sends mail via Resend HTTP API.
type Client struct {
	apiKey     string
	from       string
	httpClient *http.Client
}

// New builds a Resend client. apiKey and from are required.
func New(apiKey, from string) (*Client, error) {
	apiKey = strings.TrimSpace(apiKey)
	from = strings.TrimSpace(from)
	if apiKey == "" {
		return nil, fmt.Errorf("resend: API key is required")
	}
	if from == "" {
		return nil, fmt.Errorf("resend: from address is required")
	}
	return &Client{
		apiKey: apiKey,
		from:   from,
		httpClient: &http.Client{
			Timeout: 15 * time.Second,
		},
	}, nil
}

type sendPayload struct {
	From    string   `json:"from"`
	To      []string `json:"to"`
	Subject string   `json:"subject"`
	Text    string   `json:"text"`
}

// SendNotice emails a fixed notice (no secret inside).
func (c *Client) SendNotice(ctx context.Context, toEmail, notice string) error {
	subject, text, err := mailtext.Notice(notice)
	if err != nil {
		return err
	}
	return c.send(ctx, toEmail, subject, text)
}

// SendCode emails a one-time verification or reset code. Does not log the code.
func (c *Client) SendCode(ctx context.Context, toEmail, purpose, code string) error {
	if code == "" {
		return fmt.Errorf("resend: missing code")
	}
	subject, text := mailtext.Code(purpose, code)
	return c.send(ctx, toEmail, subject, text)
}

// SendStaffTicket emails a staff invitation or MFA reset ticket (never logged).
func (c *Client) SendStaffTicket(ctx context.Context, toEmail, kind, ticket string) error {
	subject, text := mailtext.StaffTicket(kind, ticket)
	return c.send(ctx, toEmail, subject, text)
}

func (c *Client) send(ctx context.Context, toEmail, subject, text string) error {
	toEmail = strings.TrimSpace(strings.ToLower(toEmail))
	if toEmail == "" {
		return fmt.Errorf("resend: missing recipient")
	}
	body := sendPayload{From: c.from, To: []string{toEmail}, Subject: subject, Text: text}
	raw, err := json.Marshal(body)
	if err != nil {
		return fmt.Errorf("resend: marshal: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, apiURL, bytes.NewReader(raw))
	if err != nil {
		return fmt.Errorf("resend: request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+c.apiKey)
	req.Header.Set("Content-Type", "application/json")

	res, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("resend: send: %w", err)
	}
	defer res.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, 1<<20))
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return fmt.Errorf("resend: status %d", res.StatusCode)
	}
	return nil
}
