package resendverification

import (
	"context"
	"errors"
	"strings"

	"github.com/devcldkai229/glitch/services/identity/internal/application/register"
	"github.com/devcldkai229/glitch/services/identity/internal/ports"
)

// Errors for HTTP mapping.
var (
	ErrInvalidInput  = register.ErrInvalidInput
	ErrUserNotFound  = ports.ErrUserNotFound
	ErrAlreadyDone   = ports.ErrAlreadyConfirmed
	ErrRateLimited   = ports.ErrAuthRateLimited
	ErrUnavailable   = ports.ErrAuthUnavailable
	ErrNotAuthorized = ports.ErrNotAuthorized
)

// Input asks to resend the verification email.
type Input struct {
	Email string
}

// Result is returned after the provider accepts the resend request.
type Result struct {
	Email string
}

// Handler delegates to the credential provider (ResendConfirmationCode).
type Handler struct {
	Pool ports.CredentialProvider
}

// Handle resends the confirmation code email.
func (h *Handler) Handle(ctx context.Context, in Input) (Result, error) {
	email := strings.TrimSpace(strings.ToLower(in.Email))
	if !register.ValidateEmail(email) {
		return Result{}, ErrInvalidInput
	}
	if h.Pool == nil {
		return Result{}, ErrUnavailable
	}
	err := h.Pool.ResendConfirmationCode(ctx, email)
	if err != nil {
		return Result{}, mapErr(err)
	}
	return Result{Email: email}, nil
}

func mapErr(err error) error {
	switch {
	case errors.Is(err, ports.ErrAuthInvalidInput):
		return ErrInvalidInput
	case errors.Is(err, ports.ErrUserNotFound):
		return ErrUserNotFound
	case errors.Is(err, ports.ErrAlreadyConfirmed):
		return ErrAlreadyDone
	case errors.Is(err, ports.ErrNotAuthorized):
		return ErrNotAuthorized
	case errors.Is(err, ports.ErrAuthRateLimited):
		return ErrRateLimited
	default:
		return ErrUnavailable
	}
}
