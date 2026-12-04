// Package oauthgoogle signs users in with Google (authorization code + PKCE),
// implemented in Go without any external identity provider (GL-ADR-071).
//
// Flow:
//  1. Web /api/auth/oauth/google sets an HttpOnly cookie with a random value
//     and sends the browser to Start with binding = SHA-256(value).
//  2. Start stores {PKCE verifier, nonce, binding} under a random state and
//     redirects to Google.
//  3. Callback takes the state once, exchanges the code, verifies the ID token,
//     links or creates the account and redirects to the web with a one-time
//     login code (60 s) that carries the same binding.
//  4. The BFF calls Exchange with the code and the cookie value; Identity checks
//     SHA-256(value) == binding, so a code stolen or planted in another browser
//     (login CSRF) is useless.
package oauthgoogle

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/url"
	"regexp"
	"time"

	"github.com/devcldkai229/glitch/libs/go/platform/obs"
	"github.com/devcldkai229/glitch/services/identity/internal/ports"
	"github.com/google/uuid"
)

// Errors for HTTP mapping.
var (
	ErrNotConfigured = errors.New("oauthgoogle: not configured")
	ErrInvalidInput  = errors.New("oauthgoogle: invalid input")
	ErrInvalidCode   = errors.New("oauthgoogle: invalid or expired login code")
	ErrUnavailable   = errors.New("oauthgoogle: unavailable")
)

const (
	stateTTL = 10 * time.Minute
	codeTTL  = 60 * time.Second
	kindSt   = "state"
	kindCode = "code"
)

var b64Token = regexp.MustCompile(`^[A-Za-z0-9_-]{43}$`)

// Handler runs the three steps. Nil Google/Store → ErrNotConfigured.
type Handler struct {
	Google     ports.GoogleOIDC
	Store      ports.OAuthStore
	Accounts   ports.ExternalAccounts
	Sessions   ports.SessionIssuer
	WebBaseURL string // e.g. http://localhost:3000
	Now        func() time.Time
}

type stateRecord struct {
	Verifier string `json:"v"`
	Nonce    string `json:"n"`
	Binding  string `json:"b"`
}

type codeRecord struct {
	AccountID uuid.UUID `json:"a"`
	Binding   string    `json:"b"`
	AuthTime  int64     `json:"t"`
}

func (h *Handler) now() time.Time {
	if h.Now != nil {
		return h.Now().UTC()
	}
	return time.Now().UTC()
}

func (h *Handler) ready() bool {
	return h != nil && h.Google != nil && h.Store != nil && h.Accounts != nil && h.Sessions != nil
}

// Start returns the Google authorization URL. binding is base64url(SHA-256(cookie value)).
func (h *Handler) Start(ctx context.Context, binding string) (string, error) {
	if !h.ready() {
		return "", ErrNotConfigured
	}
	if !b64Token.MatchString(binding) {
		return "", ErrInvalidInput
	}
	state, verifier, nonce := random(), random(), random()
	rec, _ := json.Marshal(stateRecord{Verifier: verifier, Nonce: nonce, Binding: binding})
	if err := h.Store.Put(ctx, kindSt, state, rec, stateTTL); err != nil {
		obs.Logf(ctx, "oauth google: store state: %v", err)
		return "", ErrUnavailable
	}
	sum := sha256.Sum256([]byte(verifier))
	return h.Google.AuthCodeURL(state, nonce, base64.RawURLEncoding.EncodeToString(sum[:])), nil
}

// Callback finishes the Google leg and always returns where to send the
// browser: the web completion route with a one-time code, or the login page
// with an error flag. It never reveals why it failed.
func (h *Handler) Callback(ctx context.Context, state, code, googleErr string) string {
	fail := h.WebBaseURL + "/login?error=oauth_failed"
	if !h.ready() {
		return fail
	}
	if !b64Token.MatchString(state) {
		return fail
	}
	raw, err := h.Store.Take(ctx, kindSt, state)
	if err != nil {
		return fail
	}
	if googleErr != "" || code == "" || len(code) > 2048 {
		return fail // user cancelled or Google refused; the state is spent either way
	}
	var st stateRecord
	if json.Unmarshal(raw, &st) != nil {
		return fail
	}
	id, err := h.Google.Exchange(ctx, code, st.Verifier, st.Nonce)
	if err != nil {
		obs.Logf(ctx, "oauth google: exchange: %v", err)
		return fail
	}
	if !id.EmailVerified || id.Subject == "" || id.Email == "" {
		return fail
	}
	now := h.now()
	accountID, err := h.Accounts.LinkGoogle(ctx, id, now)
	if err != nil {
		obs.Logf(ctx, "oauth google: link: %v", err)
		return fail
	}
	otc := random()
	rec, _ := json.Marshal(codeRecord{AccountID: accountID, Binding: st.Binding, AuthTime: now.Unix()})
	if err := h.Store.Put(ctx, kindCode, otc, rec, codeTTL); err != nil {
		obs.Logf(ctx, "oauth google: store code: %v", err)
		return fail
	}
	return h.WebBaseURL + "/api/auth/oauth/complete?code=" + url.QueryEscape(otc)
}

// Exchange trades a one-time login code for tokens. proof is the raw cookie
// value whose SHA-256 was bound at Start.
func (h *Handler) Exchange(ctx context.Context, code, proof string) (ports.AuthTokens, error) {
	if !h.ready() {
		return ports.AuthTokens{}, ErrNotConfigured
	}
	if !b64Token.MatchString(code) || proof == "" || len(proof) > 256 {
		return ports.AuthTokens{}, ErrInvalidInput
	}
	raw, err := h.Store.Take(ctx, kindCode, code)
	if errors.Is(err, ports.ErrOAuthNotFound) {
		return ports.AuthTokens{}, ErrInvalidCode
	}
	if err != nil {
		return ports.AuthTokens{}, ErrUnavailable
	}
	var rec codeRecord
	if json.Unmarshal(raw, &rec) != nil {
		return ports.AuthTokens{}, ErrInvalidCode
	}
	sum := sha256.Sum256([]byte(proof))
	got := base64.RawURLEncoding.EncodeToString(sum[:])
	if subtle.ConstantTimeCompare([]byte(got), []byte(rec.Binding)) != 1 {
		return ports.AuthTokens{}, ErrInvalidCode
	}
	tok, err := h.Sessions.IssueSession(ctx, rec.AccountID, time.Unix(rec.AuthTime, 0).UTC())
	if err != nil {
		return ports.AuthTokens{}, ErrUnavailable
	}
	return tok, nil
}

// random returns 32 random bytes, base64url (43 chars).
func random() string {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		panic("oauthgoogle: crypto/rand failed: " + err.Error())
	}
	return base64.RawURLEncoding.EncodeToString(b)
}
