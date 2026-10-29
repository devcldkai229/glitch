package register

import (
	"context"
	"errors"
	"strings"

	"github.com/devcldkai229/glitch/services/identity/internal/adapters/outbound/cognito"
	"github.com/devcldkai229/glitch/services/identity/internal/ports"
)

// Errors for HTTP mapping.
var (
	ErrInvalidInput = errors.New("register: invalid input")
	ErrEmailTaken   = cognito.ErrEmailTaken
	ErrRateLimited  = cognito.ErrRateLimited
	ErrUnavailable  = cognito.ErrUnavailable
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
}

// Handler proxies Cognito SignUp. Does not create user_profiles (no onboarding).
type Handler struct {
	Pool ports.CognitoUserPool
}

// Handle registers email+password with Cognito; Cognito emails the verify code.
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
	return Result{Email: email, UserConfirmed: out.UserConfirmed}, nil
}

func mapErr(err error) error {
	switch {
	case errors.Is(err, cognito.ErrEmailTaken):
		return ErrEmailTaken
	case errors.Is(err, cognito.ErrInvalidInput):
		return ErrInvalidInput
	case errors.Is(err, cognito.ErrRateLimited):
		return ErrRateLimited
	default:
		return ErrUnavailable
	}
}
