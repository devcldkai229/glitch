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
	// SessionID is the token's refresh-token family ("sid"), if any.
	SessionID string
}

// WithPrincipal stores p on the context.
func WithPrincipal(ctx context.Context, p Principal) context.Context {
	return context.WithValue(ctx, principalKey, p)
}

const clientIPKey ctxKey = 2

// WithClientIP stores the caller's client IP (as reported by the BFF, or the
// connection's remote address) for per-source login limits.
func WithClientIP(ctx context.Context, ip string) context.Context {
	return context.WithValue(ctx, clientIPKey, ip)
}

// ClientIPFrom returns the client IP, or "" when unknown.
func ClientIPFrom(ctx context.Context) string {
	ip, _ := ctx.Value(clientIPKey).(string)
	return ip
}

// PrincipalFrom returns the principal if present.
func PrincipalFrom(ctx context.Context) (Principal, bool) {
	p, ok := ctx.Value(principalKey).(Principal)
	return p, ok
}
