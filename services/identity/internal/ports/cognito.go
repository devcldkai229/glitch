package ports

import "context"

// SignUpResult is returned after Cognito SignUp.
type SignUpResult struct {
	UserConfirmed bool
	UserSub       string
}

// CognitoUserPool is the unauthenticated Cognito app-client API surface used for register/verify.
type CognitoUserPool interface {
	SignUp(ctx context.Context, email, password string) (SignUpResult, error)
	ConfirmSignUp(ctx context.Context, email, code string) error
	ResendConfirmationCode(ctx context.Context, email string) error
}
