package opsauth

import (
	"context"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

// Audience is both the aud and the client_id of every ops token.
const Audience = "glitch-ops"

// TokenUse is the token_use claim of an ops token. User access tokens carry
// "access" and are refused here; ops tokens are refused by user verifiers.
const TokenUse = "ops_access"

var (
	// ErrMissingToken: no bearer token (401).
	ErrMissingToken = errors.New("opsauth: missing token")
	// ErrInvalidToken: signature, claims or lifetime do not verify (401).
	ErrInvalidToken = errors.New("opsauth: invalid token")
	// ErrUnavailable: the key set or Identity cannot be reached (503, fail closed).
	ErrUnavailable = errors.New("opsauth: authority unavailable")
)

// Claims are the verified claims of an ops token.
type Claims struct {
	StaffID   uuid.UUID
	SessionID uuid.UUID
	Roles     []string
	PermVer   int
	AuthTime  time.Time
	MFAAt     time.Time
	AMR       []string
	JTI       string
}

// KeyFunc returns the RSA public key for kid. It answers ErrInvalidToken for
// an unknown kid and ErrUnavailable when the key set cannot be fetched.
type KeyFunc func(ctx context.Context, kid string) (*rsa.PublicKey, error)

// Verifier checks ops tokens. Issuer comes from configuration, never from the token.
type Verifier struct {
	Issuer string
	Keys   KeyFunc
	Now    func() time.Time // tests
	Leeway time.Duration    // default 30s
}

// Verify parses bearer ("Bearer <jwt>" or the bare token).
func (v *Verifier) Verify(ctx context.Context, bearer string) (Claims, error) {
	raw := strings.TrimSpace(bearer)
	if len(raw) > 7 && strings.EqualFold(raw[:7], "bearer ") {
		raw = strings.TrimSpace(raw[7:])
	}
	if raw == "" {
		return Claims{}, ErrMissingToken
	}
	if v.Issuer == "" || v.Keys == nil {
		return Claims{}, ErrUnavailable
	}
	leeway := v.Leeway
	if leeway == 0 {
		leeway = 30 * time.Second
	}
	opts := []jwt.ParserOption{
		jwt.WithValidMethods([]string{jwt.SigningMethodRS256.Name}),
		jwt.WithIssuer(v.Issuer),
		jwt.WithAudience(Audience),
		jwt.WithExpirationRequired(),
		jwt.WithIssuedAt(),
		jwt.WithLeeway(leeway),
	}
	if v.Now != nil {
		opts = append(opts, jwt.WithTimeFunc(v.Now))
	}
	var keyErr error
	tok, err := jwt.NewParser(opts...).Parse(raw, func(t *jwt.Token) (any, error) {
		kid, _ := t.Header["kid"].(string)
		if kid == "" {
			return nil, ErrInvalidToken
		}
		k, err := v.Keys(ctx, kid)
		if err != nil {
			keyErr = err
			return nil, err
		}
		return k, nil
	})
	if errors.Is(keyErr, ErrUnavailable) {
		return Claims{}, ErrUnavailable
	}
	if err != nil || !tok.Valid {
		return Claims{}, ErrInvalidToken
	}
	mc, ok := tok.Claims.(jwt.MapClaims)
	if !ok {
		return Claims{}, ErrInvalidToken
	}
	return claimsFrom(mc)
}

func claimsFrom(mc jwt.MapClaims) (Claims, error) {
	str := func(k string) string { s, _ := mc[k].(string); return s }
	if str("token_use") != TokenUse || str("client_id") != Audience {
		return Claims{}, ErrInvalidToken
	}
	sub, err := uuid.Parse(str("sub"))
	if err != nil || sub == uuid.Nil {
		return Claims{}, ErrInvalidToken
	}
	sid, err := uuid.Parse(str("sid"))
	if err != nil || sid == uuid.Nil {
		return Claims{}, ErrInvalidToken
	}
	c := Claims{StaffID: sub, SessionID: sid, JTI: str("jti")}
	roleList, ok1 := strings1(mc["roles"])
	amr, ok2 := strings1(mc["amr"])
	if !ok1 || !ok2 {
		return Claims{}, ErrInvalidToken
	}
	c.Roles, c.AMR = roleList, amr
	for _, r := range c.Roles {
		if !KnownRole(r) {
			return Claims{}, ErrInvalidToken
		}
	}
	pv, ok := mc["perm_ver"].(float64)
	if !ok || pv < 1 || pv != float64(int(pv)) {
		return Claims{}, ErrInvalidToken
	}
	c.PermVer = int(pv)
	at, ok := mc["auth_time"].(float64)
	if !ok {
		return Claims{}, ErrInvalidToken
	}
	c.AuthTime = time.Unix(int64(at), 0)
	mfa, ok := mc["mfa_at"].(float64)
	if !ok {
		return Claims{}, ErrInvalidToken
	}
	c.MFAAt = time.Unix(int64(mfa), 0)
	return c, nil
}

func strings1(v any) ([]string, bool) {
	arr, ok := v.([]any)
	if !ok {
		return nil, false
	}
	out := make([]string, 0, len(arr))
	for _, x := range arr {
		s, ok := x.(string)
		if !ok {
			return nil, false
		}
		out = append(out, s)
	}
	return out, true
}

// JWKS fetches the ops key set from Identity's internal route
// (GET /internal/v1/ops/jwks, X-Glitch-Internal-Key). Keys are cached; an
// unknown kid triggers at most one refresh per MinRefresh.
type JWKS struct {
	URL         string
	InternalKey string
	Client      *http.Client  // default: 5s timeout
	TTL         time.Duration // default 1h
	MinRefresh  time.Duration // default 1m

	mu       sync.Mutex
	keys     map[string]*rsa.PublicKey
	fetched  time.Time
	tried    time.Time
	inflight chan struct{} // closed when the running fetch ends
}

// Key implements KeyFunc. One caller fetches at a time, without holding the
// lock over the network; the others wait for that fetch (bounded by ctx).
func (j *JWKS) Key(ctx context.Context, kid string) (*rsa.PublicKey, error) {
	ttl, minRefresh := j.TTL, j.MinRefresh
	if ttl == 0 {
		ttl = time.Hour
	}
	if minRefresh == 0 {
		minRefresh = time.Minute
	}
	j.mu.Lock()
	k, ok := j.keys[kid]
	if ok && time.Since(j.fetched) < ttl {
		j.mu.Unlock()
		return k, nil
	}
	if ch := j.inflight; ch != nil {
		j.mu.Unlock()
		select {
		case <-ch:
		case <-ctx.Done():
			if ok {
				return k, nil
			}
			return nil, ErrUnavailable
		}
		j.mu.Lock()
		defer j.mu.Unlock()
		return j.lookup(kid)
	}
	if time.Since(j.tried) < minRefresh {
		defer j.mu.Unlock()
		return j.lookup(kid)
	}
	j.tried = time.Now()
	ch := make(chan struct{})
	j.inflight = ch
	j.mu.Unlock()

	keys, err := j.fetch(ctx)

	j.mu.Lock()
	defer j.mu.Unlock()
	j.inflight = nil
	close(ch)
	if err == nil {
		j.keys, j.fetched = keys, time.Now()
	}
	return j.lookup(kid) // on error a stale key still beats an outage
}

// lookup answers from the cached set; j.mu is held.
func (j *JWKS) lookup(kid string) (*rsa.PublicKey, error) {
	if k, ok := j.keys[kid]; ok {
		return k, nil
	}
	if j.keys == nil {
		return nil, ErrUnavailable
	}
	return nil, ErrInvalidToken
}

func (j *JWKS) fetch(ctx context.Context) (map[string]*rsa.PublicKey, error) {
	if j.URL == "" || j.InternalKey == "" {
		return nil, errors.New("opsauth: JWKS URL and internal key are required")
	}
	c := j.Client
	if c == nil {
		c = &http.Client{Timeout: 5 * time.Second}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, j.URL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("X-Glitch-Internal-Key", j.InternalKey)
	resp, err := c.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("opsauth: jwks status %d", resp.StatusCode)
	}
	return ParseJWKS(io.LimitReader(resp.Body, 1<<20))
}

// ParseJWKS reads an RSA JWKS document.
func ParseJWKS(r io.Reader) (map[string]*rsa.PublicKey, error) {
	var doc struct {
		Keys []struct {
			Kty string `json:"kty"`
			Kid string `json:"kid"`
			N   string `json:"n"`
			E   string `json:"e"`
		} `json:"keys"`
	}
	if err := json.NewDecoder(r).Decode(&doc); err != nil {
		return nil, err
	}
	out := map[string]*rsa.PublicKey{}
	for _, k := range doc.Keys {
		if k.Kty != "RSA" || k.Kid == "" {
			continue
		}
		n, err1 := base64.RawURLEncoding.DecodeString(k.N)
		e, err2 := base64.RawURLEncoding.DecodeString(k.E)
		if err1 != nil || err2 != nil || len(n) < 256 || len(e) == 0 || len(e) > 4 {
			continue
		}
		out[k.Kid] = &rsa.PublicKey{N: new(big.Int).SetBytes(n), E: int(new(big.Int).SetBytes(e).Int64())}
	}
	if len(out) == 0 {
		return nil, errors.New("opsauth: jwks has no usable RSA key")
	}
	return out, nil
}
