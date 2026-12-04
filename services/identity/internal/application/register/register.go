package register

import (
	"context"
	"errors"
	"strings"

	"github.com/devcldkai229/glitch/services/identity/internal/ports"
)

// Errors for HTTP mapping.
var (
	ErrInvalidInput = errors.New("register: invalid input")
	ErrEmailTaken   = ports.ErrEmailTaken
	ErrRateLimited  = ports.ErrAuthRateLimited
	ErrUnavailable  = ports.ErrAuthUnavailable
)

// Input is the register request (password never logged by callers).
type Input struct {
	Email    string
	Password string
}

// Result is returned on successful SignUp.
type Result struct {
	Email         string
	UserConfirmed bool
	// VerificationTicket must be sent back with the code to verify-email.
	VerificationTicket string
}

// Handler delegates to the credential provider (SignUp). Does not create user_profiles (no onboarding).
type Handler struct {
	Pool ports.CredentialProvider
}

// Handle registers email+password; the provider emails the verification code.
func (h *Handler) Handle(ctx context.Context, in Input) (Result, error) {
	email := strings.TrimSpace(strings.ToLower(in.Email))
	if !ValidateEmail(email) || !ValidatePassword(in.Password) {
		return Result{}, ErrInvalidInput
	}
	if h.Pool == nil {
		return Result{}, ErrUnavailable
	}
	out, err := h.Pool.SignUp(ctx, email, in.Password)
	if err != nil {
		return Result{}, mapErr(err)
	}
	return Result{Email: email, UserConfirmed: out.UserConfirmed, VerificationTicket: out.VerificationTicket}, nil
}

func mapErr(err error) error {
	switch {
	case errors.Is(err, ports.ErrEmailTaken):
		return ErrEmailTaken
	case errors.Is(err, ports.ErrAuthInvalidInput):
		return ErrInvalidInput
	case errors.Is(err, ports.ErrAuthRateLimited):
		return ErrRateLimited
	default:
		return ErrUnavailable
	}
}
