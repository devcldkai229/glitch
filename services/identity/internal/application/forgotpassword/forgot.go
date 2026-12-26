package forgotpassword

import (
	"context"
	"errors"
	"strings"

	"github.com/devcldkai229/glitch/services/identity/internal/application/register"
	"github.com/devcldkai229/glitch/services/identity/internal/ports"
)

var (
	ErrInvalidInput = register.ErrInvalidInput
	ErrRateLimited  = ports.ErrAuthRateLimited
	ErrUnavailable  = ports.ErrAuthUnavailable
)

// Input starts a forgot-password flow.
type Input struct {
	Email string
}

// Result is returned after the provider accepts the request (anti-enumeration: always OK shape).
type Result struct {
	Email string
}

// Handler delegates to the credential provider (ForgotPassword).
type Handler struct {
	Pool ports.CredentialProvider
}

// Handle emails a reset code. UserNotFound is swallowed as success
// when the pool prevents user-existence errors (generic 202 to clients).
func (h *Handler) Handle(ctx context.Context, in Input) (Result, error) {
	email := strings.TrimSpace(strings.ToLower(in.Email))
	if !register.ValidateEmail(email) {
		return Result{}, ErrInvalidInput
	}
	if h.Pool == nil {
		return Result{}, ErrUnavailable
	}
	err := h.Pool.ForgotPassword(ctx, email)
	if err != nil {
		switch {
		case errors.Is(err, ports.ErrUserNotFound):
			// Anti-enumeration: same success response.
			return Result{Email: email}, nil
		case errors.Is(err, ports.ErrAuthInvalidInput):
			return Result{}, ErrInvalidInput
		case errors.Is(err, ports.ErrAuthRateLimited):
			return Result{}, ErrRateLimited
		default:
			return Result{}, ErrUnavailable
		}
	}
	return Result{Email: email}, nil
}
