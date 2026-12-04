package ports

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
)

// ErrOAuthNotFound means a state or one-time code is unknown, expired or already used.
var ErrOAuthNotFound = errors.New("oauth: not found")

// OAuthStore keeps short-lived OAuth records (state, one-time login codes).
// Take is atomic get-and-delete, so every record is usable once.
type OAuthStore interface {
	Put(ctx context.Context, kind, key string, value []byte, ttl time.Duration) error
	Take(ctx context.Context, kind, key string) ([]byte, error)
}

// GoogleIdentity is the verified content of a Google ID token.
type GoogleIdentity struct {
	Subject       string
	Email         string
	EmailVerified bool
}

// GoogleOIDC is the Google authorization-code + PKCE client.
type GoogleOIDC interface {
	AuthCodeURL(state, nonce, codeChallenge string) string
	// Exchange trades the code for an ID token and verifies it (signature,
	// issuer, audience, expiry, nonce).
	Exchange(ctx context.Context, code, codeVerifier, nonce string) (GoogleIdentity, error)
}

// ExternalAccounts links an external identity to a local account.
type ExternalAccounts interface {
	// LinkGoogle returns the account for the Google subject, linking it to the
	// account with the same verified email or creating one.
	LinkGoogle(ctx context.Context, id GoogleIdentity, now time.Time) (uuid.UUID, error)
}

// SessionIssuer starts a refresh family and returns tokens for an account.
type SessionIssuer interface {
	IssueSession(ctx context.Context, accountID uuid.UUID, authTime time.Time) (AuthTokens, error)
}
