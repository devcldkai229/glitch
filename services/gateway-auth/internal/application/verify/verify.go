package verify

import (
	"context"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// Claims are the subset we care about after signature validation.
type Claims struct {
	Subject  string
	Issuer   string
	TokenUse string
	ClientID string
}

// Verifier validates Bearer access tokens.
type Verifier interface {
	Verify(ctx context.Context, bearer string) (Claims, error)
}

// JWKSVerifier fetches keys from a JWKS URL and validates Cognito-style access tokens.
type JWKSVerifier struct {
	Issuer   string
	ClientID string
	JWKSURL  string
	TTL      time.Duration
	Client   *http.Client

	mu      sync.RWMutex
	keys    map[string]*rsa.PublicKey
	fetched time.Time
}

// Verify parses and validates a Bearer token string (with or without "Bearer " prefix).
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
		return Claims{}, fmt.Errorf("%w: %v", ErrInvalidToken, err)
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
	v.mu.RUnlock()

	if err := v.refresh(ctx); err != nil {
		return nil, err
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
		return errors.New("verify: JWKS_URL is required")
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
		return fmt.Errorf("verify: jwks status %d", resp.StatusCode)
	}
	var doc jwksDoc
	if err := json.NewDecoder(resp.Body).Decode(&doc); err != nil {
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
	v.mu.Unlock()
	return nil
}

// StaticVerifier uses an in-memory RSA public key (fixture mode).
type StaticVerifier struct {
	Issuer    string
	ClientID  string
	PublicKey *rsa.PublicKey
	KeyID     string
}

// Verify validates a fixture-signed token.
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
	clientID, _ := m["client_id"].(string)
	if clientID == "" {
		// ID tokens use aud; access tokens use client_id (Cognito).
		switch aud := m["aud"].(type) {
		case string:
			clientID = aud
		case []any:
			if len(aud) > 0 {
				if s, ok := aud[0].(string); ok {
					clientID = s
				}
			}
		}
	}
	if expectedClientID != "" && clientID != expectedClientID {
		return Claims{}, ErrInvalidAudience
	}
	if tokenUse != "" && tokenUse != "access" && tokenUse != "id" {
		return Claims{}, ErrInvalidToken
	}
	if tokenUse == "" {
		tokenUse = "access"
	}

	return Claims{
		Subject:  sub,
		Issuer:   iss,
		TokenUse: tokenUse,
		ClientID: clientID,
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
	Alg string `json:"alg"`
	Use string `json:"use"`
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
	ErrMissingToken    = errors.New("verify: missing bearer token")
	ErrInvalidToken    = errors.New("verify: invalid token")
	ErrInvalidAudience = errors.New("verify: invalid audience/client_id")
	ErrUnknownKey      = errors.New("verify: unknown kid")
)
