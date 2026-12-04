package auth

import "context"

type ctxKey int

const principalKey ctxKey = 1

// Principal is the verified access-token actor (Identity-issued, GL-ADR-065).
type Principal struct {
	Issuer   string
	Subject  string
	ClientID string
	TokenUse string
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
