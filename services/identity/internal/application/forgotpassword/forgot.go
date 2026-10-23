package forgotpassword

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
	ErrRateLimited  = cognito.ErrRateLimited
	ErrUnavailable  = cognito.ErrUnavailable
)

// Input starts a Cognito forgot-password flow.
type Input struct {
	Email string
}

// Result is returned after Cognito accepts the request (anti-enumeration: always OK shape).
type Result struct {
	Email string
}

// Handler proxies Cognito ForgotPassword.
type Handler struct {
	Pool ports.CognitoUserPool
}

// Handle asks Cognito to email a reset code. UserNotFound is swallowed as success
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
		case errors.Is(err, cognito.ErrUserNotFound):
			// Anti-enumeration: same success response.
			return Result{Email: email}, nil
		case errors.Is(err, cognito.ErrInvalidInput):
			return Result{}, ErrInvalidInput
		case errors.Is(err, cognito.ErrRateLimited):
			return Result{}, ErrRateLimited
		default:
			return Result{}, ErrUnavailable
		}
	}
	return Result{Email: email}, nil
}
