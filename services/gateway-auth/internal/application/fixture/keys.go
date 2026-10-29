package fixture

import (
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"math/big"
	"sync"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

const keyID = "glitch-fixture-1"

// KeyMaterial holds a local RSA key pair for AUTH_MODE=fixture.
type KeyMaterial struct {
	Private *rsa.PrivateKey
	Public  *rsa.PublicKey
	KeyID   string
	Issuer  string
	Client  string
}

var (
	globalMu sync.Mutex
	global   *KeyMaterial
)

// Ensure returns a process-wide fixture key pair.
func Ensure(issuer, clientID string) (*KeyMaterial, error) {
	globalMu.Lock()
	defer globalMu.Unlock()
	if global != nil {
		return global, nil
	}
	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return nil, err
	}
	global = &KeyMaterial{
		Private: priv,
		Public:  &priv.PublicKey,
		KeyID:   keyID,
		Issuer:  issuer,
		Client:  clientID,
	}
	return global, nil
}

// JWKSJSON returns a JWKS document for the fixture public key.
func (k *KeyMaterial) JWKSJSON() ([]byte, error) {
	n := base64.RawURLEncoding.EncodeToString(k.Public.N.Bytes())
	e := base64.RawURLEncoding.EncodeToString(big.NewInt(int64(k.Public.E)).Bytes())
	doc := map[string]any{
		"keys": []map[string]string{{
			"kid": k.KeyID,
			"kty": "RSA",
			"alg": "RS256",
			"use": "sig",
			"n":   n,
			"e":   e,
		}},
	}
	return json.Marshal(doc)
}

// MintAccessToken creates a short-lived fixture access token.
func (k *KeyMaterial) MintAccessToken(subject string, ttl time.Duration) (string, error) {
	if ttl <= 0 {
		ttl = time.Hour
	}
	now := time.Now()
	claims := jwt.MapClaims{
		"sub":       subject,
		"iss":       k.Issuer,
		"client_id": k.Client,
		"token_use": "access",
		"iat":       now.Unix(),
		"exp":       now.Add(ttl).Unix(),
	}
	token := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
	token.Header["kid"] = k.KeyID
	return token.SignedString(k.Private)
}
