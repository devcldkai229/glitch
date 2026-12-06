// Package googleoidc is a minimal Google OpenID Connect client: authorization
// URL with PKCE, code exchange, and ID-token verification against Google's
// JWKS (RS256, issuer, audience, expiry, nonce). No SDK, no external IdP.
package googleoidc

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
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/devcldkai229/glitch/services/identity/internal/ports"
	"github.com/golang-jwt/jwt/v5"
)

// Google endpoints (overridable for tests).
const (
	DefaultAuthURL  = "https://accounts.google.com/o/oauth2/v2/auth"
	DefaultTokenURL = "https://oauth2.googleapis.com/token"
	DefaultJWKSURL  = "https://www.googleapis.com/oauth2/v3/certs"
)

var validIssuers = map[string]bool{"https://accounts.google.com": true, "accounts.google.com": true}

// Config configures the client.
type Config struct {
	ClientID     string
	ClientSecret string
	RedirectURL  string
	AuthURL      string
	TokenURL     string
	JWKSURL      string
	// HostedDomain, when set, accepts only Google Workspace accounts of that
	// domain (the signed "hd" claim; the authorize hint alone is not enough).
	HostedDomain string
	HTTP         *http.Client // default: 10 s timeout
}

// Client implements ports.GoogleOIDC.
type Client struct {
	cfg Config

	mu      sync.RWMutex
	keys    map[string]*rsa.PublicKey
	fetched time.Time
}

var _ ports.GoogleOIDC = (*Client)(nil)

// New validates the configuration.
func New(cfg Config) (*Client, error) {
	if cfg.ClientID == "" || cfg.ClientSecret == "" || cfg.RedirectURL == "" {
		return nil, errors.New("googleoidc: client id, secret and redirect URL are required")
	}
	if cfg.AuthURL == "" {
		cfg.AuthURL = DefaultAuthURL
	}
	if cfg.TokenURL == "" {
		cfg.TokenURL = DefaultTokenURL
	}
	if cfg.JWKSURL == "" {
		cfg.JWKSURL = DefaultJWKSURL
	}
	if cfg.HTTP == nil {
		cfg.HTTP = &http.Client{Timeout: 10 * time.Second}
	}
	return &Client{cfg: cfg}, nil
}

// AuthCodeURL builds the Google authorization URL (code flow, S256 PKCE).
func (c *Client) AuthCodeURL(state, nonce, codeChallenge string) string {
	q := url.Values{
		"client_id":             {c.cfg.ClientID},
		"redirect_uri":          {c.cfg.RedirectURL},
		"response_type":         {"code"},
		"scope":                 {"openid email profile"},
		"state":                 {state},
		"nonce":                 {nonce},
		"code_challenge":        {codeChallenge},
		"code_challenge_method": {"S256"},
		"prompt":                {"select_account"},
	}
	return c.cfg.AuthURL + "?" + q.Encode()
}

// Exchange trades the code for tokens and verifies the ID token.
func (c *Client) Exchange(ctx context.Context, code, verifier, nonce string) (ports.GoogleIdentity, error) {
	form := url.Values{
		"grant_type":    {"authorization_code"},
		"code":          {code},
		"redirect_uri":  {c.cfg.RedirectURL},
		"client_id":     {c.cfg.ClientID},
		"client_secret": {c.cfg.ClientSecret},
		"code_verifier": {verifier},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.cfg.TokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return ports.GoogleIdentity{}, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	res, err := c.cfg.HTTP.Do(req)
	if err != nil {
		return ports.GoogleIdentity{}, fmt.Errorf("googleoidc: token: %w", err)
	}
	defer res.Body.Close()
	body, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err != nil {
		return ports.GoogleIdentity{}, fmt.Errorf("googleoidc: token body: %w", err)
	}
	if res.StatusCode != http.StatusOK {
		return ports.GoogleIdentity{}, fmt.Errorf("googleoidc: token status %d", res.StatusCode)
	}
	var tok struct {
		IDToken string `json:"id_token"`
	}
	if err := json.Unmarshal(body, &tok); err != nil || tok.IDToken == "" {
		return ports.GoogleIdentity{}, errors.New("googleoidc: no id_token")
	}
	return c.Verify(ctx, tok.IDToken, nonce)
}

// Verify checks an ID token: RS256 with a Google key, iss, aud, exp, nonce.
func (c *Client) Verify(ctx context.Context, idToken, nonce string) (ports.GoogleIdentity, error) {
	parser := jwt.NewParser(
		jwt.WithValidMethods([]string{jwt.SigningMethodRS256.Name}),
		jwt.WithAudience(c.cfg.ClientID),
		jwt.WithExpirationRequired(),
		jwt.WithLeeway(30*time.Second),
	)
	var claims jwt.MapClaims
	_, err := parser.ParseWithClaims(idToken, &claims, func(t *jwt.Token) (interface{}, error) {
		kid, _ := t.Header["kid"].(string)
		if kid == "" {
			return nil, errors.New("googleoidc: missing kid")
		}
		return c.key(ctx, kid)
	})
	if err != nil {
		return ports.GoogleIdentity{}, fmt.Errorf("googleoidc: id token: %w", err)
	}
	iss, _ := claims["iss"].(string)
	if !validIssuers[iss] {
		return ports.GoogleIdentity{}, errors.New("googleoidc: wrong issuer")
	}
	if got, _ := claims["nonce"].(string); nonce == "" || got != nonce {
		return ports.GoogleIdentity{}, errors.New("googleoidc: nonce mismatch")
	}
	// azp, when present, must be our client too (a token minted for another
	// client that lists us in aud is not a login to GLITCH).
	if azp, ok := claims["azp"].(string); ok && azp != c.cfg.ClientID {
		return ports.GoogleIdentity{}, errors.New("googleoidc: wrong azp")
	}
	if c.cfg.HostedDomain != "" {
		if hd, _ := claims["hd"].(string); !strings.EqualFold(hd, c.cfg.HostedDomain) {
			return ports.GoogleIdentity{}, errors.New("googleoidc: wrong hosted domain")
		}
	}
	sub, _ := claims["sub"].(string)
	email, _ := claims["email"].(string)
	verified := false
	switch v := claims["email_verified"].(type) {
	case bool:
		verified = v
	case string:
		verified = v == "true"
	}
	return ports.GoogleIdentity{Subject: sub, Email: strings.ToLower(strings.TrimSpace(email)), EmailVerified: verified}, nil
}

func (c *Client) key(ctx context.Context, kid string) (*rsa.PublicKey, error) {
	c.mu.RLock()
	k, ok := c.keys[kid]
	fresh := time.Since(c.fetched) < time.Hour
	c.mu.RUnlock()
	if ok && fresh {
		return k, nil
	}
	// Unknown kid or stale set: refetch, at most once per minute.
	c.mu.RLock()
	recent := time.Since(c.fetched) < time.Minute
	c.mu.RUnlock()
	if !recent {
		if err := c.refresh(ctx); err != nil && !ok {
			return nil, err
		}
	}
	c.mu.RLock()
	defer c.mu.RUnlock()
	if k, ok := c.keys[kid]; ok {
		return k, nil
	}
	return nil, errors.New("googleoidc: unknown kid")
}

func (c *Client) refresh(ctx context.Context) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.cfg.JWKSURL, nil)
	if err != nil {
		return err
	}
	res, err := c.cfg.HTTP.Do(req)
	if err != nil {
		return fmt.Errorf("googleoidc: jwks: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("googleoidc: jwks status %d", res.StatusCode)
	}
	var doc struct {
		Keys []struct {
			Kid, Kty, N, E string
		} `json:"keys"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&doc); err != nil {
		return fmt.Errorf("googleoidc: jwks decode: %w", err)
	}
	keys := map[string]*rsa.PublicKey{}
	for _, k := range doc.Keys {
		if k.Kty != "RSA" {
			continue
		}
		n, err1 := base64.RawURLEncoding.DecodeString(k.N)
		e, err2 := base64.RawURLEncoding.DecodeString(k.E)
		if err1 != nil || err2 != nil || len(e) == 0 || len(e) > 4 {
			continue
		}
		keys[k.Kid] = &rsa.PublicKey{N: new(big.Int).SetBytes(n), E: int(new(big.Int).SetBytes(e).Int64())}
	}
	c.mu.Lock()
	c.keys = keys
	c.fetched = time.Now()
	c.mu.Unlock()
	return nil
}
