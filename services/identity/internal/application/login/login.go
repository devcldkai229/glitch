package login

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
	ErrInvalidInput     = register.ErrInvalidInput
	ErrNotAuthorized    = cognito.ErrNotAuthorized
	ErrUserNotConfirmed = cognito.ErrUserNotConfirmed
	ErrUserNotFound     = cognito.ErrUserNotFound
	ErrRateLimited      = cognito.ErrRateLimited
	ErrUnavailable      = cognito.ErrUnavailable
)

// Input is email+password for Cognito USER_PASSWORD_AUTH (never log password).
type Input struct {
	Email    string
	Password string
}

// Result holds Cognito tokens for the BFF only.
type Result struct {
	AccessToken  string
	IDToken      string
	RefreshToken string
	ExpiresIn    int32
	TokenType    string
}

// Handler proxies Cognito InitiateAuth USER_PASSWORD_AUTH.
type Handler struct {
	Pool ports.CognitoUserPool
}

// Handle authenticates against Cognito. Intended for NextAuth BFF, not browser axios.
func (h *Handler) Handle(ctx context.Context, in Input) (Result, error) {
	email := strings.TrimSpace(strings.ToLower(in.Email))
	if !register.ValidateEmail(email) || strings.TrimSpace(in.Password) == "" {
		return Result{}, ErrInvalidInput
	}
	if h.Pool == nil {
		return Result{}, ErrUnavailable
	}
	tok, err := h.Pool.InitiatePasswordAuth(ctx, email, in.Password)
	if err != nil {
		return Result{}, mapErr(err)
	}
	return Result{
		AccessToken:  tok.AccessToken,
		IDToken:      tok.IDToken,
		RefreshToken: tok.RefreshToken,
		ExpiresIn:    tok.ExpiresIn,
		TokenType:    tok.TokenType,
	}, nil
}

func mapErr(err error) error {
	switch {
	case errors.Is(err, cognito.ErrNotAuthorized),
		errors.Is(err, cognito.ErrUserNotFound):
		// Anti-enumeration: same invalid credentials for missing user when Cognito returns NotAuthorized.
		return ErrNotAuthorized
	case errors.Is(err, cognito.ErrUserNotConfirmed):
		return ErrUserNotConfirmed
	case errors.Is(err, cognito.ErrInvalidInput):
		return ErrInvalidInput
	case errors.Is(err, cognito.ErrRateLimited):
		return ErrRateLimited
	default:
		return ErrUnavailable
	}
}
