package unit_test

import (
	"context"
	"errors"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	cip "github.com/aws/aws-sdk-go-v2/service/cognitoidentityprovider"
	"github.com/aws/aws-sdk-go-v2/service/cognitoidentityprovider/types"
	"github.com/devcldkai229/glitch/services/identity/internal/adapters/outbound/cognito"
)

func TestMapAPIError(t *testing.T) {
	t.Parallel()

	msg := aws.String("user is already confirmed")
	tests := []struct {
		name string
		err  error
		want error
	}{
		{name: "nil", err: nil, want: nil},
		{name: "username_exists", err: &types.UsernameExistsException{}, want: cognito.ErrEmailTaken},
		{name: "invalid_password", err: &types.InvalidPasswordException{}, want: cognito.ErrInvalidInput},
		{name: "invalid_parameter", err: &types.InvalidParameterException{}, want: cognito.ErrInvalidInput},
		{name: "code_mismatch", err: &types.CodeMismatchException{}, want: cognito.ErrInvalidCode},
		{name: "expired_code", err: &types.ExpiredCodeException{}, want: cognito.ErrInvalidCode},
		{name: "user_not_found", err: &types.UserNotFoundException{}, want: cognito.ErrUserNotFound},
		{name: "user_not_confirmed", err: &types.UserNotConfirmedException{}, want: cognito.ErrUserNotConfirmed},
		{name: "not_authorized_confirmed", err: &types.NotAuthorizedException{Message: msg}, want: cognito.ErrAlreadyConfirm},
		{name: "not_authorized", err: &types.NotAuthorizedException{Message: aws.String("bad")}, want: cognito.ErrNotAuthorized},
		{name: "limit_exceeded", err: &types.LimitExceededException{}, want: cognito.ErrRateLimited},
		{name: "too_many_requests", err: &types.TooManyRequestsException{}, want: cognito.ErrRateLimited},
		{name: "too_many_failed", err: &types.TooManyFailedAttemptsException{}, want: cognito.ErrRateLimited},
		{name: "code_delivery", err: &types.CodeDeliveryFailureException{}, want: cognito.ErrUnavailable},
		{name: "internal", err: &types.InternalErrorException{}, want: cognito.ErrUnavailable},
		{name: "unknown", err: errors.New("network boom"), want: cognito.ErrUnavailable},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := cognito.MapAPIError(tc.err)
			if !errors.Is(got, tc.want) {
				t.Fatalf("MapAPIError(%T)=%v want %v", tc.err, got, tc.want)
			}
		})
	}
}

// fakeAPI implements cognito.API without network I/O.
type fakeAPI struct {
	signUpIn   *cip.SignUpInput
	confirmIn  *cip.ConfirmSignUpInput
	resendIn   *cip.ResendConfirmationCodeInput
	signUpOut  *cip.SignUpOutput
	signUpErr  error
	confirmErr error
	resendErr  error
}

func (f *fakeAPI) SignUp(_ context.Context, params *cip.SignUpInput, _ ...func(*cip.Options)) (*cip.SignUpOutput, error) {
	f.signUpIn = params
	if f.signUpErr != nil {
		return nil, f.signUpErr
	}
	if f.signUpOut != nil {
		return f.signUpOut, nil
	}
	return &cip.SignUpOutput{}, nil
}

func (f *fakeAPI) ConfirmSignUp(_ context.Context, params *cip.ConfirmSignUpInput, _ ...func(*cip.Options)) (*cip.ConfirmSignUpOutput, error) {
	f.confirmIn = params
	if f.confirmErr != nil {
		return nil, f.confirmErr
	}
	return &cip.ConfirmSignUpOutput{}, nil
}

func (f *fakeAPI) ResendConfirmationCode(_ context.Context, params *cip.ResendConfirmationCodeInput, _ ...func(*cip.Options)) (*cip.ResendConfirmationCodeOutput, error) {
	f.resendIn = params
	if f.resendErr != nil {
		return nil, f.resendErr
	}
	return &cip.ResendConfirmationCodeOutput{}, nil
}

func (f *fakeAPI) InitiateAuth(_ context.Context, params *cip.InitiateAuthInput, _ ...func(*cip.Options)) (*cip.InitiateAuthOutput, error) {
	if f.signUpErr != nil {
		return nil, f.signUpErr
	}
	_ = params
	return &cip.InitiateAuthOutput{
		AuthenticationResult: &types.AuthenticationResultType{
			AccessToken:  aws.String("access"),
			IdToken:      aws.String("id"),
			RefreshToken: aws.String("refresh"),
			ExpiresIn:    3600,
			TokenType:    aws.String("Bearer"),
		},
	}, nil
}

func (f *fakeAPI) ForgotPassword(_ context.Context, params *cip.ForgotPasswordInput, _ ...func(*cip.Options)) (*cip.ForgotPasswordOutput, error) {
	if f.signUpErr != nil {
		return nil, f.signUpErr
	}
	_ = params
	return &cip.ForgotPasswordOutput{}, nil
}

func (f *fakeAPI) ConfirmForgotPassword(_ context.Context, params *cip.ConfirmForgotPasswordInput, _ ...func(*cip.Options)) (*cip.ConfirmForgotPasswordOutput, error) {
	if f.confirmErr != nil {
		return nil, f.confirmErr
	}
	_ = params
	return &cip.ConfirmForgotPasswordOutput{}, nil
}

func TestClientSignUp_MapsResult(t *testing.T) {
	t.Parallel()
	api := &fakeAPI{
		signUpOut: &cip.SignUpOutput{
			UserConfirmed: false,
			UserSub:       aws.String("sub-123"),
		},
	}
	c := cognito.NewClientWithAPI(api, "client-abc")
	out, err := c.SignUp(context.Background(), "user@example.com", "StrongPass12")
	if err != nil {
		t.Fatal(err)
	}
	if out.UserConfirmed || out.UserSub != "sub-123" {
		t.Fatalf("result=%+v", out)
	}
	if aws.ToString(api.signUpIn.ClientId) != "client-abc" {
		t.Fatalf("clientId=%s", aws.ToString(api.signUpIn.ClientId))
	}
	if aws.ToString(api.signUpIn.Username) != "user@example.com" {
		t.Fatalf("username=%s", aws.ToString(api.signUpIn.Username))
	}
}

func TestClientSignUp_MapsError(t *testing.T) {
	t.Parallel()
	api := &fakeAPI{signUpErr: &types.UsernameExistsException{}}
	c := cognito.NewClientWithAPI(api, "client-abc")
	_, err := c.SignUp(context.Background(), "user@example.com", "StrongPass12")
	if !errors.Is(err, cognito.ErrEmailTaken) {
		t.Fatalf("err=%v", err)
	}
}

func TestClientConfirmAndResend_PassClientID(t *testing.T) {
	t.Parallel()
	api := &fakeAPI{}
	c := cognito.NewClientWithAPI(api, "client-abc")

	if err := c.ConfirmSignUp(context.Background(), "user@example.com", "999999"); err != nil {
		t.Fatal(err)
	}
	if aws.ToString(api.confirmIn.ClientId) != "client-abc" ||
		aws.ToString(api.confirmIn.Username) != "user@example.com" ||
		aws.ToString(api.confirmIn.ConfirmationCode) != "999999" {
		t.Fatalf("confirm input=%+v", api.confirmIn)
	}

	if err := c.ResendConfirmationCode(context.Background(), "user@example.com"); err != nil {
		t.Fatal(err)
	}
	if aws.ToString(api.resendIn.ClientId) != "client-abc" ||
		aws.ToString(api.resendIn.Username) != "user@example.com" {
		t.Fatalf("resend input=%+v", api.resendIn)
	}
}

func TestClientConfirm_MapsInvalidCode(t *testing.T) {
	t.Parallel()
	api := &fakeAPI{confirmErr: &types.CodeMismatchException{}}
	c := cognito.NewClientWithAPI(api, "client-abc")
	err := c.ConfirmSignUp(context.Background(), "user@example.com", "bad")
	if !errors.Is(err, cognito.ErrInvalidCode) {
		t.Fatalf("err=%v", err)
	}
}
