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

// SendTempPassword emails a one-time temporary password. Does not log the password.
func (c *Client) SendTempPassword(ctx context.Context, toEmail, tempPassword string) error {
	toEmail = strings.TrimSpace(strings.ToLower(toEmail))
	if toEmail == "" || tempPassword == "" {
		return fmt.Errorf("resend: missing recipient or password")
	}
	body := sendPayload{
		From:    c.from,
		To:      []string{toEmail},
		Subject: "Your GLITCH temporary password",
		Text: "Your temporary password is ready.\n\n" +
			"Use it to sign in, then change your password when that feature is available.\n\n" +
			"Temporary password: " + tempPassword + "\n\n" +
			"If you did not request this, contact support.\n",
	}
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
