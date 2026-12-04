package login

import (
	"context"
	"errors"
	"strings"

	"github.com/devcldkai229/glitch/services/identity/internal/application/register"
	"github.com/devcldkai229/glitch/services/identity/internal/ports"
)

// Errors for HTTP mapping.
var (
	ErrInvalidInput     = register.ErrInvalidInput
	ErrNotAuthorized    = ports.ErrNotAuthorized
	ErrUserNotConfirmed = ports.ErrUserNotConfirmed
	ErrUserNotFound     = ports.ErrUserNotFound
	ErrRateLimited      = ports.ErrAuthRateLimited
	ErrUnavailable      = ports.ErrAuthUnavailable
)

// Input is email+password for password login (never log password).
type Input struct {
	Email    string
	Password string
}

// Result holds Identity-issued tokens for the BFF only.
type Result struct {
	AccessToken  string
	IDToken      string
	RefreshToken string
	ExpiresIn    int32
	TokenType    string
}

// Handler checks the password via the credential provider.
type Handler struct {
	Pool ports.CredentialProvider
}

// Handle authenticates the account. Intended for NextAuth BFF, not browser axios.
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
	case errors.Is(err, ports.ErrNotAuthorized),
		errors.Is(err, ports.ErrUserNotFound):
		// Anti-enumeration: same invalid credentials for missing user and wrong password.
		return ErrNotAuthorized
	case errors.Is(err, ports.ErrUserNotConfirmed):
		return ErrUserNotConfirmed
	case errors.Is(err, ports.ErrAuthInvalidInput):
		return ErrInvalidInput
	case errors.Is(err, ports.ErrAuthRateLimited):
		return ErrRateLimited
	default:
		return ErrUnavailable
	}
}
