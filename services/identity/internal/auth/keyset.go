package auth

import (
	"context"
	"crypto/rsa"
	"fmt"
	"strings"

	"github.com/golang-jwt/jwt/v5"
)

// KeySetVerifier validates access tokens against keys held in-process. Identity
// issues the tokens itself (GL-ADR-071), so it verifies them without fetching
// its own JWKS over HTTP. Same rules as JWKSVerifier: RS256, exact issuer,
// expiry required, token_use=access, matching client_id.
type KeySetVerifier struct {
	Issuer   string
	ClientID string
	Key      func(kid string) *rsa.PublicKey
}

// Verify parses and validates a Bearer access token.
func (v *KeySetVerifier) Verify(_ context.Context, bearer string) (Claims, error) {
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
		if kid == "" || v.Key == nil {
			return nil, ErrInvalidToken
		}
		key := v.Key(kid)
		if key == nil {
			return nil, ErrUnknownKey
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
