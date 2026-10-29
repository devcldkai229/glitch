package ports

import "context"

// SignUpResult is returned after Cognito SignUp.
type SignUpResult struct {
	UserConfirmed bool
	UserSub       string
}

// AuthTokens is returned after Cognito USER_PASSWORD_AUTH (BFF/session only).
type AuthTokens struct {
	AccessToken  string
	IDToken      string
	RefreshToken string
	ExpiresIn    int32
	TokenType    string
}

// CognitoUserPool is the unauthenticated Cognito app-client API surface used for register/verify/login/reset.
type CognitoUserPool interface {
	SignUp(ctx context.Context, email, password string) (SignUpResult, error)
	ConfirmSignUp(ctx context.Context, email, code string) error
	ResendConfirmationCode(ctx context.Context, email string) error
	InitiatePasswordAuth(ctx context.Context, email, password string) (AuthTokens, error)
	ForgotPassword(ctx context.Context, email string) error
	ConfirmForgotPassword(ctx context.Context, email, code, newPassword string) error
}
