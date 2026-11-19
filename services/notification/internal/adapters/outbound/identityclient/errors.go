package identityclient

// Sentinel errors are per service (some map onto the service's ports
// errors); resolver.go itself is a byte-identical copy across services.

import (
	"fmt"

	"github.com/devcldkai229/glitch/services/notification/internal/ports"
)

var (
	// ErrUnavailable means Identity could not be reached or returned a non-success status.
	ErrUnavailable = fmt.Errorf("identityclient: %w", ports.ErrUnavailable)
	// ErrNotFound means no profile for the OIDC pair.
	ErrNotFound = fmt.Errorf("identityclient: %w", ports.ErrNotFound)
	// ErrInactive means the account exists but status ≠ ACTIVE.
	ErrInactive = fmt.Errorf("identityclient: %w", ports.ErrInactive)
)
