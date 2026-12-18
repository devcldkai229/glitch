// Package expopush is the Expo Push API client (GL-ADR-069,
// contracts/notification-push.md). It sends only what the dispatcher built:
// a generic title and body and ids in data, never message content. Push
// tokens and provider error text are never logged.
package expopush

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/devcldkai229/glitch/services/notification/internal/ports"
)

// DefaultBaseURL is Expo's push API root.
const DefaultBaseURL = "https://exp.host/--/api/v2/push"

// MaxBatch is Expo's limit of messages (and receipt ids) per request.
const MaxBatch = 100

// ErrBatch means the whole request failed (network, 5xx, 429, bad body) and
// every message in it should be retried.
var ErrBatch = errors.New("expopush: batch failed")

// Client calls Expo. HTTP must carry a timeout (and a circuit breaker).
type Client struct {
	BaseURL     string
	AccessToken string // optional (Expo enhanced push security)
	HTTP        *http.Client
}

var _ ports.PushSender = (*Client)(nil)

type message struct {
	To        string            `json:"to"`
	Title     string            `json:"title"`
	Body      string            `json:"body"`
	Data      map[string]string `json:"data,omitempty"`
	Priority  string            `json:"priority"`
	ChannelID string            `json:"channelId"`
	Sound     string            `json:"sound"`
}

type ticket struct {
	Status  string `json:"status"`
	ID      string `json:"id"`
	Details struct {
		Error string `json:"error"`
	} `json:"details"`
}

func (c *Client) base() string {
	if c.BaseURL == "" {
		return DefaultBaseURL
	}
	return strings.TrimRight(c.BaseURL, "/")
}

func (c *Client) post(ctx context.Context, path string, body any, out any) error {
	raw, err := json.Marshal(body)
	if err != nil {
		return fmt.Errorf("%w: encode", ErrBatch)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base()+path, bytes.NewReader(raw))
	if err != nil {
		return fmt.Errorf("%w: request", ErrBatch)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	if c.AccessToken != "" {
		req.Header.Set("Authorization", "Bearer "+c.AccessToken)
	}
	res, err := c.HTTP.Do(req)
	if err != nil {
		return fmt.Errorf("%w: transport", ErrBatch)
	}
	defer res.Body.Close()
	data, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err != nil {
		return fmt.Errorf("%w: read", ErrBatch)
	}
	if res.StatusCode != http.StatusOK {
		// Status only: the body may echo tokens.
		return fmt.Errorf("%w: status %d", ErrBatch, res.StatusCode)
	}
	if err := json.Unmarshal(data, out); err != nil {
		return fmt.Errorf("%w: decode", ErrBatch)
	}
	return nil
}

// errorCode keeps provider errors to a bounded set (metric labels, logs).
func errorCode(e string) string {
	switch e {
	case "DeviceNotRegistered", "MessageTooBig", "MessageRateExceeded", "InvalidCredentials", "MismatchSenderId":
		return e
	default:
		return "error"
	}
}

// Send implements ports.PushSender.
func (c *Client) Send(ctx context.Context, msgs []ports.PushMessage) ([]ports.PushSendResult, error) {
	if len(msgs) == 0 {
		return nil, nil
	}
	if len(msgs) > MaxBatch {
		return nil, fmt.Errorf("%w: %d messages over the batch limit", ErrBatch, len(msgs))
	}
	body := make([]message, len(msgs))
	for i, m := range msgs {
		body[i] = message{To: m.To, Title: m.Title, Body: m.Body, Data: m.Data, Priority: "high", ChannelID: "default", Sound: "default"}
	}
	var out struct {
		Data []ticket `json:"data"`
	}
	if err := c.post(ctx, "/send", body, &out); err != nil {
		return nil, err
	}
	if len(out.Data) != len(msgs) {
		return nil, fmt.Errorf("%w: %d tickets for %d messages", ErrBatch, len(out.Data), len(msgs))
	}
	res := make([]ports.PushSendResult, len(msgs))
	for i, t := range out.Data {
		if t.Status == "ok" && t.ID != "" {
			res[i] = ports.PushSendResult{TicketID: t.ID}
		} else {
			res[i] = ports.PushSendResult{Error: errorCode(t.Details.Error)}
		}
	}
	return res, nil
}

// Receipts implements ports.PushSender.
func (c *Client) Receipts(ctx context.Context, ticketIDs []string) (map[string]string, error) {
	if len(ticketIDs) == 0 {
		return map[string]string{}, nil
	}
	if len(ticketIDs) > MaxBatch {
		return nil, fmt.Errorf("%w: %d receipts over the batch limit", ErrBatch, len(ticketIDs))
	}
	var out struct {
		Data map[string]ticket `json:"data"`
	}
	if err := c.post(ctx, "/getReceipts", map[string][]string{"ids": ticketIDs}, &out); err != nil {
		return nil, err
	}
	res := make(map[string]string, len(out.Data))
	for id, r := range out.Data {
		if r.Status == "ok" {
			res[id] = ""
		} else {
			res[id] = errorCode(r.Details.Error)
		}
	}
	return res, nil
}
