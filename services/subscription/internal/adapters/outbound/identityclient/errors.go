package identityclient

// Sentinel errors are per service (some map onto the service's ports
// errors); resolver.go itself is a byte-identical copy across services.

import (
	"errors"
)

var (
	// ErrUnavailable means Identity could not be reached or returned a non-success status.
	ErrUnavailable = errors.New("identityclient: unavailable")
	// ErrNotFound means no profile for the OIDC pair.
	ErrNotFound = errors.New("identityclient: not found")
	// ErrInactive means the account exists but status ≠ ACTIVE.
	ErrInactive = errors.New("identityclient: inactive")
)
