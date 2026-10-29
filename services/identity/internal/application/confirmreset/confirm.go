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

// Input completes Cognito ConfirmForgotPassword with a server-generated temp password.
type Input struct {
	Email string
	Code  string
}

// Result is returned on successful reset (password only delivered by email).
type Result struct {
	Email string
}

// Handler confirms the reset code, sets a temp password, emails it via Resend.
type Handler struct {
	Pool ports.CognitoUserPool
	Mail ports.TransactionalEmail
}

// Handle: Cognito ConfirmForgotPassword first, then email temp password.
// If mail fails after Cognito success → ErrUnavailable (password already changed).
func (h *Handler) Handle(ctx context.Context, in Input) (Result, error) {
	email := strings.TrimSpace(strings.ToLower(in.Email))
	code := strings.TrimSpace(in.Code)
	if !register.ValidateEmail(email) || code == "" || len(code) > 64 {
		return Result{}, ErrInvalidInput
	}
	if h.Pool == nil || h.Mail == nil {
		return Result{}, ErrUnavailable
	}

	temp, err := generateTempPassword()
	if err != nil {
		return Result{}, ErrUnavailable
	}

	err = h.Pool.ConfirmForgotPassword(ctx, email, code, temp)
	if err != nil {
		switch {
		case errors.Is(err, cognito.ErrInvalidCode):
			return Result{}, ErrInvalidCode
		case errors.Is(err, cognito.ErrInvalidInput):
			return Result{}, ErrInvalidInput
		case errors.Is(err, cognito.ErrUserNotFound):
			return Result{}, ErrInvalidCode
		case errors.Is(err, cognito.ErrRateLimited):
			return Result{}, ErrRateLimited
		default:
			return Result{}, ErrUnavailable
		}
	}

	if err := h.Mail.SendTempPassword(ctx, email, temp); err != nil {
		// Password already set in Cognito; do not return it in the HTTP body.
		return Result{}, ErrUnavailable
	}
	return Result{Email: email}, nil
}
