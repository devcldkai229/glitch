package auth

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
)

const maxJWKSBodyBytes = 1 << 20 // 1 MiB

// Claims are the subset we care about after signature validation.
type Claims struct {
	Subject  string
	Issuer   string
	TokenUse string
	ClientID string
	AuthTime int64 // auth_time (unix seconds); 0 if absent
	// Exp is the token expiry; a WS session never outlives the token it was opened with.
	Exp time.Time
}

// Verifier validates Identity-issued access tokens.
type Verifier interface {
	Verify(ctx context.Context, bearer string) (Claims, error)
}

// JWKSVerifier fetches keys from a JWKS URL and validates Identity-issued access tokens.
type JWKSVerifier struct {
	Issuer       string
	ClientID     string
	JWKSURL      string
	TTL          time.Duration
	MinRefresh   time.Duration
	Client       *http.Client
	MaxBodyBytes int64

	mu          sync.RWMutex
	keys        map[string]*rsa.PublicKey
	fetched     time.Time
	lastRefresh time.Time
}

// Verify parses and validates a Bearer access token.
func (v *JWKSVerifier) Verify(ctx context.Context, bearer string) (Claims, error) {
	tokenStr := strings.TrimSpace(bearer)
	tokenStr = strings.TrimPrefix(tokenStr, "Bearer ")
	tokenStr = strings.TrimPrefix(tokenStr, "bearer ")
	tokenStr = strings.TrimSpace(tokenStr)
	if tokenStr == "" {
		return Claims{}, ErrMissingToken
	}

	parser := jwt.NewParser(
		jwt.WithValidMethods([]string{jwt.SigningMethodRS256.Name}),
		jwt.WithIssuer(v.Issuer),
		jwt.WithExpirationRequired(),
	)

	token, err := parser.Parse(tokenStr, func(t *jwt.Token) (interface{}, error) {
		kid, _ := t.Header["kid"].(string)
		if kid == "" {
			return nil, ErrInvalidToken
		}
		key, err := v.key(ctx, kid)
		if err != nil {
			return nil, err
		}
		return key, nil
	})
	if err != nil {
		switch {
		case errors.Is(err, ErrJWKSUnavailable), errors.Is(err, ErrUnknownKey):
			return Claims{}, err
		default:
			return Claims{}, fmt.Errorf("%w: %v", ErrInvalidToken, err)
		}
	}

	mapClaims, ok := token.Claims.(jwt.MapClaims)
	if !ok || !token.Valid {
		return Claims{}, ErrInvalidToken
	}
	return mapToClaims(mapClaims, v.ClientID)
}

func (v *JWKSVerifier) key(ctx context.Context, kid string) (*rsa.PublicKey, error) {
	v.mu.RLock()
	if key, ok := v.keys[kid]; ok && time.Since(v.fetched) < v.TTL {
		v.mu.RUnlock()
		return key, nil
	}
	needRefresh := true
	minRefresh := v.MinRefresh
	if minRefresh <= 0 {
		minRefresh = time.Minute
	}
	if time.Since(v.lastRefresh) < minRefresh && len(v.keys) > 0 {
		if _, ok := v.keys[kid]; !ok && !v.fetched.IsZero() {
			v.mu.RUnlock()
			return nil, ErrUnknownKey
		}
		if key, ok := v.keys[kid]; ok {
			v.mu.RUnlock()
			return key, nil
		}
		needRefresh = time.Since(v.lastRefresh) >= minRefresh
	}
	v.mu.RUnlock()

	if needRefresh {
		if err := v.refresh(ctx); err != nil {
			v.mu.RLock()
			key, ok := v.keys[kid]
			v.mu.RUnlock()
			if ok {
				return key, nil
			}
			return nil, fmt.Errorf("%w: %v", ErrJWKSUnavailable, err)
		}
	}

	v.mu.RLock()
	defer v.mu.RUnlock()
	key, ok := v.keys[kid]
	if !ok {
		return nil, ErrUnknownKey
	}
	return key, nil
}

func (v *JWKSVerifier) refresh(ctx context.Context) error {
	if v.JWKSURL == "" {
		return errors.New("auth: JWKS_URL is required")
	}
	client := v.Client
	if client == nil {
		client = http.DefaultClient
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, v.JWKSURL, nil)
	if err != nil {
		return err
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("auth: jwks status %d", resp.StatusCode)
	}
	limit := v.MaxBodyBytes
	if limit <= 0 {
		limit = maxJWKSBodyBytes
	}
	body := io.LimitReader(resp.Body, limit+1)
	raw, err := io.ReadAll(body)
	if err != nil {
		return err
	}
	if int64(len(raw)) > limit {
		return errors.New("auth: jwks body too large")
	}
	var doc jwksDoc
	if err := json.Unmarshal(raw, &doc); err != nil {
		return err
	}
	keys := make(map[string]*rsa.PublicKey, len(doc.Keys))
	for _, k := range doc.Keys {
		if k.Kty != "RSA" || k.N == "" || k.E == "" {
			continue
		}
		pub, err := rsaPublicKey(k.N, k.E)
		if err != nil {
			continue
		}
		keys[k.Kid] = pub
	}
	v.mu.Lock()
	v.keys = keys
	v.fetched = time.Now()
	v.lastRefresh = time.Now()
	v.mu.Unlock()
	return nil
}

// StaticVerifier uses an in-memory RSA public key (unit tests only).
type StaticVerifier struct {
	Issuer    string
	ClientID  string
	PublicKey *rsa.PublicKey
}

// Verify validates a fixture-signed access token.
func (v *StaticVerifier) Verify(_ context.Context, bearer string) (Claims, error) {
	tokenStr := strings.TrimSpace(bearer)
	tokenStr = strings.TrimPrefix(tokenStr, "Bearer ")
	tokenStr = strings.TrimPrefix(tokenStr, "bearer ")
	tokenStr = strings.TrimSpace(tokenStr)
	if tokenStr == "" {
		return Claims{}, ErrMissingToken
	}

	parser := jwt.NewParser(
		jwt.WithValidMethods([]string{jwt.SigningMethodRS256.Name}),
		jwt.WithIssuer(v.Issuer),
		jwt.WithExpirationRequired(),
	)
	token, err := parser.Parse(tokenStr, func(t *jwt.Token) (interface{}, error) {
		return v.PublicKey, nil
	})
	if err != nil {
		return Claims{}, fmt.Errorf("%w: %v", ErrInvalidToken, err)
	}
	mapClaims, ok := token.Claims.(jwt.MapClaims)
	if !ok || !token.Valid {
		return Claims{}, ErrInvalidToken
	}
	return mapToClaims(mapClaims, v.ClientID)
}

func mapToClaims(m jwt.MapClaims, expectedClientID string) (Claims, error) {
	sub, _ := m["sub"].(string)
	iss, _ := m["iss"].(string)
	if sub == "" || iss == "" {
		return Claims{}, ErrInvalidToken
	}
	tokenUse, _ := m["token_use"].(string)
	if tokenUse != "access" {
		return Claims{}, ErrInvalidTokenUse
	}
	clientID, _ := m["client_id"].(string)
	if clientID == "" {
		return Claims{}, ErrInvalidAudience
	}
	if expectedClientID != "" && clientID != expectedClientID {
		return Claims{}, ErrInvalidAudience
	}
	var authTime int64
	switch v := m["auth_time"].(type) {
	case float64:
		authTime = int64(v)
	case int64:
		authTime = v
	case json.Number:
		if n, err := v.Int64(); err == nil {
			authTime = n
		}
	}
	exp, err := m.GetExpirationTime()
	if err != nil || exp == nil {
		return Claims{}, ErrInvalidToken
	}
	return Claims{
		Subject:  sub,
		Issuer:   iss,
		TokenUse: tokenUse,
		ClientID: clientID,
		AuthTime: authTime,
		Exp:      exp.Time,
	}, nil
}

type jwksDoc struct {
	Keys []jwkKey `json:"keys"`
}

type jwkKey struct {
	Kid string `json:"kid"`
	Kty string `json:"kty"`
	N   string `json:"n"`
	E   string `json:"e"`
}

func rsaPublicKey(nB64, eB64 string) (*rsa.PublicKey, error) {
	nb, err := base64.RawURLEncoding.DecodeString(nB64)
	if err != nil {
		return nil, err
	}
	eb, err := base64.RawURLEncoding.DecodeString(eB64)
	if err != nil {
		return nil, err
	}
	var eInt int
	for _, b := range eb {
		eInt = eInt<<8 + int(b)
	}
	return &rsa.PublicKey{N: new(big.Int).SetBytes(nb), E: eInt}, nil
}

// Sentinel errors.
var (
	ErrMissingToken    = errors.New("auth: missing bearer token")
	ErrInvalidToken    = errors.New("auth: invalid token")
	ErrInvalidTokenUse = errors.New("auth: token_use must be access")
	ErrInvalidAudience = errors.New("auth: invalid audience/client_id")
	ErrUnknownKey      = errors.New("auth: unknown kid")
	ErrJWKSUnavailable = errors.New("auth: jwks unavailable")
	ErrHeaderMismatch  = errors.New("auth: forward-auth header mismatch")
)
