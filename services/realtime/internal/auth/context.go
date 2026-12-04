package auth

import (
	"context"
	"time"
)

type ctxKey int

const principalKey ctxKey = 1

// Principal is the verified access-token actor (Identity-issued, GL-ADR-071).
type Principal struct {
	Issuer   string
	Subject  string
	ClientID string
	TokenUse string
	// AuthTime is auth_time (unix seconds). Zero if absent.
	AuthTime int64
	// Exp is the access-token expiry.
	Exp time.Time
}

// WithPrincipal stores p on the context.
func WithPrincipal(ctx context.Context, p Principal) context.Context {
	return context.WithValue(ctx, principalKey, p)
}

// PrincipalFrom returns the principal if present.
func PrincipalFrom(ctx context.Context) (Principal, bool) {
	p, ok := ctx.Value(principalKey).(Principal)
	return p, ok
}

// RequireRecentAuth reports whether AuthTime is within maxAge of now.
func RequireRecentAuth(p Principal, maxAge time.Duration) bool {
	if p.AuthTime <= 0 || maxAge <= 0 {
		return false
	}
	authAt := time.Unix(p.AuthTime, 0)
	return !authAt.After(time.Now()) && time.Since(authAt) <= maxAge
}
