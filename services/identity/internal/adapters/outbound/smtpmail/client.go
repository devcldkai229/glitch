// Package smtpmail sends Identity's transactional mail over SMTP. In local
// development it points at Mailpit (deploy/docker, UI on :8025), so no mail
// leaves the machine.
package smtpmail

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"mime"
	"net"
	"net/mail"
	"net/smtp"
	"strings"
	"time"

	"github.com/devcldkai229/glitch/services/identity/internal/adapters/outbound/mailtext"
)

// Config configures the SMTP client.
type Config struct {
	Addr     string // host:port, e.g. localhost:1025 (Mailpit)
	From     string // From address, e.g. "GLITCH <no-reply@glitch.local>"
	Username string // optional; AUTH PLAIN only over TLS or to loopback
	Password string
	Timeout  time.Duration // whole send; default 10s
}

// Client sends plain-text mail.
type Client struct {
	cfg  Config
	from *mail.Address
	host string
}

// New validates the configuration.
func New(cfg Config) (*Client, error) {
	if strings.TrimSpace(cfg.Addr) == "" {
		return nil, errors.New("smtpmail: SMTP_ADDR is required")
	}
	host, _, err := net.SplitHostPort(cfg.Addr)
	if err != nil {
		return nil, fmt.Errorf("smtpmail: SMTP_ADDR: %w", err)
	}
	from, err := mail.ParseAddress(cfg.From)
	if err != nil {
		return nil, fmt.Errorf("smtpmail: SMTP_FROM: %w", err)
	}
	if cfg.Timeout <= 0 {
		cfg.Timeout = 10 * time.Second
	}
	return &Client{cfg: cfg, from: from, host: host}, nil
}

// SendNotice emails a fixed notice (no secret inside).
func (c *Client) SendNotice(ctx context.Context, toEmail, notice string) error {
	subject, body, err := mailtext.Notice(notice)
	if err != nil {
		return err
	}
	return c.send(ctx, toEmail, subject, body)
}

// SendCode emails a one-time code (never logged).
func (c *Client) SendCode(ctx context.Context, toEmail, purpose, code string) error {
	if code == "" {
		return errors.New("smtpmail: missing code")
	}
	subject, body := mailtext.Code(purpose, code)
	return c.send(ctx, toEmail, subject, body)
}

// SendStaffTicket emails a staff invitation or MFA reset ticket (never logged).
func (c *Client) SendStaffTicket(ctx context.Context, toEmail, kind, ticket string) error {
	subject, body := mailtext.StaffTicket(kind, ticket)
	return c.send(ctx, toEmail, subject, body)
}

func (c *Client) send(ctx context.Context, toEmail, subject, body string) error {
	to, err := mail.ParseAddress(strings.TrimSpace(toEmail))
	if err != nil {
		return errors.New("smtpmail: invalid recipient")
	}
	ctx, cancel := context.WithTimeout(ctx, c.cfg.Timeout)
	defer cancel()
	var d net.Dialer
	conn, err := d.DialContext(ctx, "tcp", c.cfg.Addr)
	if err != nil {
		return fmt.Errorf("smtpmail: dial: %w", err)
	}
	if dl, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(dl)
	}
	cl, err := smtp.NewClient(conn, c.host)
	if err != nil {
		_ = conn.Close()
		return fmt.Errorf("smtpmail: hello: %w", err)
	}
	defer func() { _ = cl.Close() }()
	if ok, _ := cl.Extension("STARTTLS"); ok {
		if err := cl.StartTLS(&tls.Config{ServerName: c.host, MinVersion: tls.VersionTLS12}); err != nil {
			return fmt.Errorf("smtpmail: starttls: %w", err)
		}
	} else if !loopbackHost(c.host) {
		// Codes and temporary passwords never cross a network in clear text;
		// only a relay on this machine (Mailpit) may skip TLS.
		return errors.New("smtpmail: relay offers no STARTTLS; refusing to send in clear text")
	}
	if c.cfg.Username != "" {
		// net/smtp refuses PLAIN auth without TLS unless the server is loopback.
		if err := cl.Auth(smtp.PlainAuth("", c.cfg.Username, c.cfg.Password, c.host)); err != nil {
			return fmt.Errorf("smtpmail: auth: %w", err)
		}
	}
	if err := cl.Mail(c.from.Address); err != nil {
		return fmt.Errorf("smtpmail: mail from: %w", err)
	}
	if err := cl.Rcpt(to.Address); err != nil {
		return fmt.Errorf("smtpmail: rcpt: %w", err)
	}
	w, err := cl.Data()
	if err != nil {
		return fmt.Errorf("smtpmail: data: %w", err)
	}
	msg := "From: " + c.from.String() + "\r\n" +
		"To: " + to.String() + "\r\n" +
		"Subject: " + mime.QEncoding.Encode("utf-8", subject) + "\r\n" +
		"Date: " + time.Now().UTC().Format(time.RFC1123Z) + "\r\n" +
		"MIME-Version: 1.0\r\n" +
		"Content-Type: text/plain; charset=utf-8\r\n" +
		"Content-Transfer-Encoding: 8bit\r\n\r\n" +
		strings.ReplaceAll(body, "\n", "\r\n")
	if _, err := w.Write([]byte(msg)); err != nil {
		_ = w.Close()
		return fmt.Errorf("smtpmail: write: %w", err)
	}
	if err := w.Close(); err != nil {
		return fmt.Errorf("smtpmail: close data: %w", err)
	}
	return cl.Quit()
}

// loopbackHost reports a relay on this machine (Mailpit in dev).
func loopbackHost(h string) bool {
	if strings.EqualFold(h, "localhost") {
		return true
	}
	ip := net.ParseIP(h)
	return ip != nil && ip.IsLoopback()
}
