// Package authcfg reads and validates the access-token verification settings
// shared by every GLITCH Go service (GL-ADR-065: Identity is the issuer).
//
//	AUTH_ISSUER     exact iss claim, an https URL used as an identifier
//	                (e.g. https://auth.glitch.local); it need not be reachable
//	AUTH_CLIENT_ID  exact client_id claim (glitch-web)
//	JWKS_URL        where Identity publishes its public keys
//	                (http://localhost:8081/.well-known/jwks.json in dev)
//
// The issuer and the JWKS URL always come from configuration, never from a token.
package authcfg

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"strings"
)

// ErrInvalid wraps every configuration error.
var ErrInvalid = errors.New("authcfg: invalid configuration")

// Settings are the validated verification settings.
type Settings struct {
	Issuer   string
	ClientID string
	JWKSURL  string
}

// FromEnv reads AUTH_ISSUER, AUTH_CLIENT_ID and JWKS_URL and validates them.
func FromEnv() (Settings, error) {
	s := Settings{
		Issuer:   strings.TrimSpace(os.Getenv("AUTH_ISSUER")),
		ClientID: strings.TrimSpace(os.Getenv("AUTH_CLIENT_ID")),
		JWKSURL:  strings.TrimSpace(os.Getenv("JWKS_URL")),
	}
	return s, s.Validate()
}

// Validate checks the three settings.
func (s Settings) Validate() error {
	if err := ValidateIssuer(s.Issuer); err != nil {
		return err
	}
	if s.ClientID == "" {
		return fmt.Errorf("%w: AUTH_CLIENT_ID is required", ErrInvalid)
	}
	return ValidateJWKSURL(s.JWKSURL)
}

// ValidateIssuer requires an absolute https URL without query or fragment.
func ValidateIssuer(raw string) error {
	u, err := url.Parse(raw)
	if raw == "" || err != nil || u.Scheme != "https" || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return fmt.Errorf("%w: AUTH_ISSUER must be an https URL such as https://auth.glitch.local", ErrInvalid)
	}
	return nil
}

// ValidateJWKSURL requires https, or plain http only to a loopback or
// in-cluster host (localhost, 127.0.0.1, host.docker.internal, a bare
// container name), so keys are never fetched in clear text over a network.
func ValidateJWKSURL(raw string) error {
	u, err := url.Parse(raw)
	if raw == "" || err != nil || u.Host == "" || u.User != nil || u.Fragment != "" {
		return fmt.Errorf("%w: JWKS_URL must be an absolute URL", ErrInvalid)
	}
	switch u.Scheme {
	case "https":
		return nil
	case "http":
		if localHost(u.Hostname()) {
			return nil
		}
		return fmt.Errorf("%w: JWKS_URL may use http only for a local host", ErrInvalid)
	default:
		return fmt.Errorf("%w: JWKS_URL must be http(s)", ErrInvalid)
	}
}

func localHost(h string) bool {
	h = strings.ToLower(h)
	if h == "localhost" || h == "host.docker.internal" {
		return true
	}
	if ip := net.ParseIP(h); ip != nil {
		return ip.IsLoopback()
	}
	// A bare container name on the Compose network (no dots), e.g. "identity".
	return h != "" && !strings.Contains(h, ".")
}
