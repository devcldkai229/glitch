package ports

import (
	"context"
	"errors"
)

// SignUpResult is returned after SignUp.
type SignUpResult struct {
	UserConfirmed bool
	UserSub       string
	// VerificationTicket goes back to the client that registered only; with
	// the emailed code it verifies the email (GL-ADR-065). Never logged.
	VerificationTicket string
}

// AuthTokens are issued by Identity itself (GL-ADR-065) and handed to the BFF only.
// IDToken is always empty: GLITCH issues access + refresh tokens, no OIDC ID token.
type AuthTokens struct {
	AccessToken  string
	IDToken      string
	RefreshToken string
	ExpiresIn    int32
	TokenType    string
}

// CredentialProvider is the email/password account surface behind the public
// /auth/* routes (register, verify, login, reset). Identity implements it with
// its own account store (adapters/outbound/localauth); there is no external IdP.
type CredentialProvider interface {
	SignUp(ctx context.Context, email, password string) (SignUpResult, error)
	ConfirmSignUp(ctx context.Context, email, code, ticket string) error
	ResendConfirmationCode(ctx context.Context, email string) error
	InitiatePasswordAuth(ctx context.Context, email, password string) (AuthTokens, error)
	ForgotPassword(ctx context.Context, email string) error
	ConfirmForgotPassword(ctx context.Context, email, code, newPassword string) error
}

// TokenSessions rotates and revokes refresh tokens (BFF only).
type TokenSessions interface {
	// Refresh rotates a refresh token. Reusing a rotated token revokes its whole family.
	Refresh(ctx context.Context, refreshToken string) (AuthTokens, error)
	// Revoke ends the refresh-token family of refreshToken. Unknown tokens are not an error.
	Revoke(ctx context.Context, refreshToken string) error
}

// Sentinel errors shared by the credential use cases and their HTTP mapping.
var (
	ErrEmailTaken       = errors.New("auth: email already registered")
	ErrAuthInvalidInput = errors.New("auth: invalid input")
	ErrInvalidCode      = errors.New("auth: invalid or expired code")
	ErrUserNotFound     = errors.New("auth: user not found")
	ErrNotAuthorized    = errors.New("auth: not authorized")
	ErrUserNotConfirmed = errors.New("auth: user not confirmed")
	ErrAuthRateLimited  = errors.New("auth: rate limited")
	ErrAuthUnavailable  = errors.New("auth: unavailable")
	ErrAlreadyConfirmed = errors.New("auth: already confirmed")
	ErrInvalidRefresh   = errors.New("auth: invalid refresh token")
)
