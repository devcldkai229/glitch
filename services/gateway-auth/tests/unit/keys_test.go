// Test-only RSA key pair; production has no way to mint tokens (GL-ADR-065).
package unit_test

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

const keyID = "test-key-1"

// keyMaterial holds the test key pair.
type keyMaterial struct {
	Private *rsa.PrivateKey
	Public  *rsa.PublicKey
	KeyID   string
	Issuer  string
	Client  string
}

var (
	globalMu sync.Mutex
	global   *keyMaterial
)

// ensureKeys returns a process-wide test key pair.
func ensureKeys(issuer, clientID string) (*keyMaterial, error) {
	globalMu.Lock()
	defer globalMu.Unlock()
	if global != nil {
		return global, nil
	}
	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return nil, err
	}
	global = &keyMaterial{
		Private: priv,
		Public:  &priv.PublicKey,
		KeyID:   keyID,
		Issuer:  issuer,
		Client:  clientID,
	}
	return global, nil
}

// JWKSJSON returns a JWKS document for the test public key.
func (k *keyMaterial) JWKSJSON() ([]byte, error) {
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

// MintAccessToken creates a short-lived test access token.
func (k *keyMaterial) MintAccessToken(subject string, ttl time.Duration) (string, error) {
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
