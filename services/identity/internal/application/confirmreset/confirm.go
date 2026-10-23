package confirmreset

import (
	"context"
	"errors"
	"strings"

	"github.com/devcldkai229/glitch/services/identity/internal/adapters/outbound/cognito"
	"github.com/devcldkai229/glitch/services/identity/internal/application/register"
	"github.com/devcldkai229/glitch/services/identity/internal/ports"
)

var (
	ErrInvalidInput = register.ErrInvalidInput
	ErrInvalidCode  = cognito.ErrInvalidCode
	ErrRateLimited  = cognito.ErrRateLimited
	ErrUnavailable  = cognito.ErrUnavailable
)

// Input completes Cognito ConfirmForgotPassword.
type Input struct {
	Email       string
	Code        string
	NewPassword string
}

// Result is returned on successful reset.
type Result struct {
	Email string
}

// Handler proxies Cognito ConfirmForgotPassword.
type Handler struct {
	Pool ports.CognitoUserPool
}

// Handle sets a new password using the emailed code. Never logs password/code.
func (h *Handler) Handle(ctx context.Context, in Input) (Result, error) {
	email := strings.TrimSpace(strings.ToLower(in.Email))
	code := strings.TrimSpace(in.Code)
	if !register.ValidateEmail(email) || code == "" || len(code) > 64 {
		return Result{}, ErrInvalidInput
	}
	if !register.ValidatePassword(in.NewPassword) {
		return Result{}, ErrInvalidInput
	}
	if h.Pool == nil {
		return Result{}, ErrUnavailable
	}
	err := h.Pool.ConfirmForgotPassword(ctx, email, code, in.NewPassword)
	if err != nil {
		switch {
		case errors.Is(err, cognito.ErrInvalidCode):
			return Result{}, ErrInvalidCode
		case errors.Is(err, cognito.ErrInvalidInput):
			return Result{}, ErrInvalidInput
		case errors.Is(err, cognito.ErrUserNotFound):
			// Do not reveal whether the email exists.
			return Result{}, ErrInvalidCode
		case errors.Is(err, cognito.ErrRateLimited):
			return Result{}, ErrRateLimited
		default:
			return Result{}, ErrUnavailable
		}
	}
	return Result{Email: email}, nil
}
