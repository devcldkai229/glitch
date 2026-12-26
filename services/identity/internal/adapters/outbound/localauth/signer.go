package localauth

import (
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"
	"os"
	"strings"
	"time"

	"github.com/devcldkai229/glitch/services/identity/internal/ports"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

// Signer issues RS256 access tokens with the claims every GLITCH verifier
// expects (services/*/internal/auth/verify.go): iss, sub, token_use=access,
// client_id, auth_time, exp. It also publishes the JWKS of the current key
// plus retired public keys, so tokens signed before a rotation stay valid.
type Signer struct {
	issuer   string
	clientID string
	ttl      time.Duration
	key      *rsa.PrivateKey
	kid      string
	public   map[string]*rsa.PublicKey
	jwks     []byte
}

// SignerConfig configures NewSigner.
type SignerConfig struct {
	Issuer         string
	ClientID       string
	AccessTTL      time.Duration
	KeyFile        string   // PEM private key (PKCS#1 or PKCS#8), current signing key
	PreviousKeys   []string // PEM files (public or private) still accepted for verification
	MinRSAKeyBytes int      // default 256 (2048 bits)
}

// NewSigner loads the signing key. The key never leaves this process; it is
// never logged and the JWKS carries only public parts.
func NewSigner(cfg SignerConfig) (*Signer, error) {
	if cfg.Issuer == "" || cfg.ClientID == "" {
		return nil, errors.New("localauth: issuer and client id are required")
	}
	if cfg.AccessTTL <= 0 {
		cfg.AccessTTL = 15 * time.Minute
	}
	minBytes := cfg.MinRSAKeyBytes
	if minBytes == 0 {
		minBytes = 256
	}
	priv, err := loadPrivateKey(cfg.KeyFile)
	if err != nil {
		return nil, err
	}
	if priv.N.BitLen()/8 < minBytes {
		return nil, fmt.Errorf("localauth: signing key must be at least %d bits", minBytes*8)
	}
	s := &Signer{
		issuer:   cfg.Issuer,
		clientID: cfg.ClientID,
		ttl:      cfg.AccessTTL,
		key:      priv,
		kid:      KeyID(&priv.PublicKey),
		public:   map[string]*rsa.PublicKey{},
	}
	s.public[s.kid] = &priv.PublicKey
	for _, f := range cfg.PreviousKeys {
		f = strings.TrimSpace(f)
		if f == "" {
			continue
		}
		pub, err := loadPublicKey(f)
		if err != nil {
			return nil, err
		}
		s.public[KeyID(pub)] = pub
	}
	s.jwks, err = buildJWKS(s.kid, s.public)
	if err != nil {
		return nil, err
	}
	return s, nil
}

// Issuer is the configured iss claim.
func (s *Signer) Issuer() string { return s.issuer }

// ClientID is the configured client_id claim.
func (s *Signer) ClientID() string { return s.clientID }

// AccessTTL is the lifetime of issued access tokens.
func (s *Signer) AccessTTL() time.Duration { return s.ttl }

// CurrentKID is the kid of the signing key.
func (s *Signer) CurrentKID() string { return s.kid }

// JWKS returns the public key set document (application/json).
func (s *Signer) JWKS() []byte { return s.jwks }

// PublicKey returns the verification key for kid, or nil.
func (s *Signer) PublicKey(kid string) *rsa.PublicKey { return s.public[kid] }

// Sign issues an access token for subject. sid is the refresh-token family
// the token belongs to (empty for none); Identity uses it to tie a device
// session to its refresh tokens. Other verifiers ignore it.
func (s *Signer) Sign(subject, sid string, authTime, now time.Time) (string, error) {
	claims := jwt.MapClaims{
		"iss":       s.issuer,
		"sub":       subject,
		"token_use": "access",
		"client_id": s.clientID,
		"auth_time": authTime.Unix(),
		"iat":       now.Unix(),
		"nbf":       now.Unix(),
		"exp":       now.Add(s.ttl).Unix(),
		"jti":       uuid.NewString(),
	}
	if sid != "" {
		claims["sid"] = sid
	}
	t := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
	t.Header["kid"] = s.kid
	t.Header["typ"] = "at+jwt"
	return t.SignedString(s.key)
}

// OpsClaims are the claims of an ops token (contracts/ops/ops-auth.md).
type OpsClaims struct {
	StaffID   string
	SessionID string
	Roles     []string
	PermVer   int
	AuthTime  time.Time
	MFAAt     time.Time
	AMR       []string
}

// SignOps issues an ops token (token_use=ops_access, aud=client_id). Use it
// only on the ops Signer, whose issuer and key differ from the user Signer:
// user verifiers refuse the token_use, ops verifiers refuse user tokens.
func (s *Signer) SignOps(c OpsClaims, now time.Time) (string, error) {
	if c.StaffID == "" || c.SessionID == "" || c.PermVer < 1 {
		return "", errors.New("localauth: ops token needs staff, session and policy version")
	}
	roles := c.Roles
	if roles == nil {
		roles = []string{}
	}
	claims := jwt.MapClaims{
		"iss":       s.issuer,
		"aud":       s.clientID,
		"client_id": s.clientID,
		"token_use": "ops_access",
		"sub":       c.StaffID,
		"sid":       c.SessionID,
		"roles":     roles,
		"perm_ver":  c.PermVer,
		"auth_time": c.AuthTime.Unix(),
		"mfa_at":    c.MFAAt.Unix(),
		"amr":       c.AMR,
		"iat":       now.Unix(),
		"nbf":       now.Unix(),
		"exp":       now.Add(s.ttl).Unix(),
		"jti":       uuid.NewString(),
	}
	t := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
	t.Header["kid"] = s.kid
	t.Header["typ"] = "at+jwt"
	return t.SignedString(s.key)
}

// KeyID is a stable kid: base64url(SHA-256(SubjectPublicKeyInfo))[:16].
func KeyID(pub *rsa.PublicKey) string {
	der, err := x509.MarshalPKIXPublicKey(pub)
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(der)
	return base64.RawURLEncoding.EncodeToString(sum[:])[:16]
}

func readPEM(path string) (*pem.Block, error) {
	if strings.TrimSpace(path) == "" {
		return nil, errors.New("localauth: AUTH_SIGNING_KEY_FILE is required")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("localauth: read key file: %w", err)
	}
	block, _ := pem.Decode(raw)
	if block == nil {
		return nil, errors.New("localauth: key file is not PEM")
	}
	return block, nil
}

func loadPrivateKey(path string) (*rsa.PrivateKey, error) {
	block, err := readPEM(path)
	if err != nil {
		return nil, err
	}
	if k, err := x509.ParsePKCS1PrivateKey(block.Bytes); err == nil {
		return k, nil
	}
	k, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return nil, errors.New("localauth: key file is not an RSA private key")
	}
	rk, ok := k.(*rsa.PrivateKey)
	if !ok {
		return nil, errors.New("localauth: key file is not an RSA private key")
	}
	return rk, nil
}

func loadPublicKey(path string) (*rsa.PublicKey, error) {
	block, err := readPEM(path)
	if err != nil {
		return nil, err
	}
	switch block.Type {
	case "PUBLIC KEY":
		k, err := x509.ParsePKIXPublicKey(block.Bytes)
		if err != nil {
			return nil, fmt.Errorf("localauth: parse public key: %w", err)
		}
		rk, ok := k.(*rsa.PublicKey)
		if !ok {
			return nil, errors.New("localauth: previous key is not RSA")
		}
		return rk, nil
	case "RSA PUBLIC KEY":
		return x509.ParsePKCS1PublicKey(block.Bytes)
	default:
		priv, err := loadPrivateKey(path)
		if err != nil {
			return nil, err
		}
		return &priv.PublicKey, nil
	}
}

type jwk struct {
	Kty string `json:"kty"`
	Use string `json:"use"`
	Alg string `json:"alg"`
	Kid string `json:"kid"`
	N   string `json:"n"`
	E   string `json:"e"`
}

func buildJWKS(current string, keys map[string]*rsa.PublicKey) ([]byte, error) {
	doc := struct {
		Keys []jwk `json:"keys"`
	}{}
	add := func(kid string, k *rsa.PublicKey) {
		doc.Keys = append(doc.Keys, jwk{
			Kty: "RSA", Use: "sig", Alg: "RS256", Kid: kid,
			N: base64.RawURLEncoding.EncodeToString(k.N.Bytes()),
			E: base64.RawURLEncoding.EncodeToString(big.NewInt(int64(k.E)).Bytes()),
		})
	}
	add(current, keys[current])
	for kid, k := range keys {
		if kid != current {
			add(kid, k)
		}
	}
	return json.Marshal(doc)
}

// OpsTokens adapts the ops Signer to ports.OpsTokenSigner.
func (s *Signer) OpsTokens() ports.OpsTokenSigner { return opsTokens{s} }

type opsTokens struct{ s *Signer }

func (o opsTokens) SignOps(c ports.OpsTokenClaims, now time.Time) (string, error) {
	return o.s.SignOps(OpsClaims(c), now)
}
