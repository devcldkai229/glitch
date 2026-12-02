package identityclient

// Sentinel errors are per service (some map onto the service's ports
// errors); resolver.go itself is a byte-identical copy across services.

import (
	"fmt"

	"github.com/devcldkai229/glitch/services/realtime/internal/ports"
)

// Errors are the ports sentinels so use cases never import this adapter.
var (
	// ErrUnavailable means Identity could not be reached or returned a non-success status.
	ErrUnavailable = ports.ErrUnavailable
	// ErrNotFound means no profile for the OIDC pair; for Realtime that is an inactive actor.
	ErrNotFound = fmt.Errorf("%w: no profile for subject", ports.ErrInactive)
	// ErrInactive means the account exists but status ≠ ACTIVE.
	ErrInactive = ports.ErrInactive
)
