package resendverification

import (
	"context"
	"errors"
	"strings"

	"github.com/devcldkai229/glitch/services/identity/internal/adapters/outbound/cognito"
	"github.com/devcldkai229/glitch/services/identity/internal/application/register"
	"github.com/devcldkai229/glitch/services/identity/internal/ports"
)

// Errors for HTTP mapping.
var (
	ErrInvalidInput  = register.ErrInvalidInput
	ErrUserNotFound  = cognito.ErrUserNotFound
	ErrAlreadyDone   = cognito.ErrAlreadyConfirm
	ErrRateLimited   = cognito.ErrRateLimited
	ErrUnavailable   = cognito.ErrUnavailable
	ErrNotAuthorized = cognito.ErrNotAuthorized
)

// Input asks Cognito to resend the verification email.
type Input struct {
	Email string
}

// Result is returned after Cognito accepts the resend request.
type Result struct {
	Email string
}

// Handler proxies Cognito ResendConfirmationCode.
type Handler struct {
	Pool ports.CognitoUserPool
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
	case errors.Is(err, cognito.ErrInvalidInput):
		return ErrInvalidInput
	case errors.Is(err, cognito.ErrUserNotFound):
		return ErrUserNotFound
	case errors.Is(err, cognito.ErrAlreadyConfirm):
		return ErrAlreadyDone
	case errors.Is(err, cognito.ErrNotAuthorized):
		return ErrNotAuthorized
	case errors.Is(err, cognito.ErrRateLimited):
		return ErrRateLimited
	default:
		return ErrUnavailable
	}
}
