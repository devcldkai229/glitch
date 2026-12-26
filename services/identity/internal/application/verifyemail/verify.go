package verifyemail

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
	ErrInvalidCode   = ports.ErrInvalidCode
	ErrUserNotFound  = ports.ErrUserNotFound
	ErrAlreadyDone   = ports.ErrAlreadyConfirmed
	ErrRateLimited   = ports.ErrAuthRateLimited
	ErrUnavailable   = ports.ErrAuthUnavailable
	ErrNotAuthorized = ports.ErrNotAuthorized
)

// Input confirms signup with the emailed code.
type Input struct {
	Email string
	Code  string
	// Ticket is the verification_ticket that register returned to this client.
	Ticket string
}

// Result is returned on successful confirmation.
type Result struct {
	Email string
}

// Handler delegates to the credential provider (ConfirmSignUp). Does not create user_profiles.
type Handler struct {
	Pool ports.CredentialProvider
}

// Handle confirms the account email.
func (h *Handler) Handle(ctx context.Context, in Input) (Result, error) {
	email := strings.TrimSpace(strings.ToLower(in.Email))
	code := strings.TrimSpace(in.Code)
	if !register.ValidateEmail(email) || code == "" || len(code) > 64 || len(in.Ticket) > 128 {
		return Result{}, ErrInvalidInput
	}
	if h.Pool == nil {
		return Result{}, ErrUnavailable
	}
	err := h.Pool.ConfirmSignUp(ctx, email, code, strings.TrimSpace(in.Ticket))
	if err != nil {
		return Result{}, mapErr(err)
	}
	return Result{Email: email}, nil
}

func mapErr(err error) error {
	switch {
	case errors.Is(err, ports.ErrInvalidCode):
		return ErrInvalidCode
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
