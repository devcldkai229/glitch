package verifyemail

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
	ErrInvalidCode   = cognito.ErrInvalidCode
	ErrUserNotFound  = cognito.ErrUserNotFound
	ErrAlreadyDone   = cognito.ErrAlreadyConfirm
	ErrRateLimited   = cognito.ErrRateLimited
	ErrUnavailable   = cognito.ErrUnavailable
	ErrNotAuthorized = cognito.ErrNotAuthorized
)

// Input confirms signup with the emailed code.
type Input struct {
	Email string
	Code  string
}

// Result is returned on successful confirmation.
type Result struct {
	Email string
}

// Handler proxies Cognito ConfirmSignUp. Does not create user_profiles.
type Handler struct {
	Pool ports.CognitoUserPool
}

// Handle confirms the Cognito user email.
func (h *Handler) Handle(ctx context.Context, in Input) (Result, error) {
	email := strings.TrimSpace(strings.ToLower(in.Email))
	code := strings.TrimSpace(in.Code)
	if !register.ValidateEmail(email) || code == "" || len(code) > 64 {
		return Result{}, ErrInvalidInput
	}
	if h.Pool == nil {
		return Result{}, ErrUnavailable
	}
	err := h.Pool.ConfirmSignUp(ctx, email, code)
	if err != nil {
		return Result{}, mapErr(err)
	}
	return Result{Email: email}, nil
}

func mapErr(err error) error {
	switch {
	case errors.Is(err, cognito.ErrInvalidCode):
		return ErrInvalidCode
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
