package confirmreset

import (
	"context"
	"errors"
	"strings"

	"github.com/devcldkai229/glitch/libs/go/platform/obs"
	"github.com/devcldkai229/glitch/services/identity/internal/application/register"
	"github.com/devcldkai229/glitch/services/identity/internal/ports"
)

var (
	ErrInvalidInput = register.ErrInvalidInput
	ErrInvalidCode  = ports.ErrInvalidCode
	ErrRateLimited  = ports.ErrAuthRateLimited
	ErrUnavailable  = ports.ErrAuthUnavailable
)

// Input completes a reset: the emailed code and the password the user chose.
type Input struct {
	Email       string
	Code        string
	NewPassword string
}

// Result is returned on a successful reset.
type Result struct {
	Email string
}

// Handler confirms the reset code and sets the new password. Every refresh
// token of the account is revoked, and the owner gets a "password changed"
// notice. No password is ever sent by email.
type Handler struct {
	Pool ports.CredentialProvider
	Mail ports.TransactionalEmail // optional: the notice is best effort
}

// Handle validates the input, confirms the code and sets the password.
func (h *Handler) Handle(ctx context.Context, in Input) (Result, error) {
	email := strings.TrimSpace(strings.ToLower(in.Email))
	code := strings.TrimSpace(in.Code)
	if !register.ValidateEmail(email) || code == "" || len(code) > 64 || !register.ValidatePassword(in.NewPassword) {
		return Result{}, ErrInvalidInput
	}
	if h.Pool == nil {
		return Result{}, ErrUnavailable
	}
	if err := h.Pool.ConfirmForgotPassword(ctx, email, code, in.NewPassword); err != nil {
		switch {
		case errors.Is(err, ports.ErrInvalidCode), errors.Is(err, ports.ErrUserNotFound):
			return Result{}, ErrInvalidCode
		case errors.Is(err, ports.ErrAuthInvalidInput):
			return Result{}, ErrInvalidInput
		case errors.Is(err, ports.ErrAuthRateLimited):
			return Result{}, ErrRateLimited
		default:
			return Result{}, ErrUnavailable
		}
	}
	if h.Mail != nil {
		if err := h.Mail.SendNotice(ctx, email, ports.EmailNoticePasswordChanged); err != nil {
			// The password is already changed; the notice is informational.
			obs.Logf(ctx, "confirmreset: password-changed notice failed: %v", err)
		}
	}
	return Result{Email: email}, nil
}
