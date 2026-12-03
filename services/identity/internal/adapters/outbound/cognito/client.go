package cognito

import (
	"context"
	"fmt"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	awshttp "github.com/aws/aws-sdk-go-v2/aws/transport/http"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	cip "github.com/aws/aws-sdk-go-v2/service/cognitoidentityprovider"
	"github.com/aws/aws-sdk-go-v2/service/cognitoidentityprovider/types"
	"github.com/devcldkai229/glitch/services/identity/internal/ports"
)

// API is the subset of Cognito Identity Provider used by Identity register/verify/reset.
type API interface {
	SignUp(ctx context.Context, params *cip.SignUpInput, optFns ...func(*cip.Options)) (*cip.SignUpOutput, error)
	ConfirmSignUp(ctx context.Context, params *cip.ConfirmSignUpInput, optFns ...func(*cip.Options)) (*cip.ConfirmSignUpOutput, error)
	ResendConfirmationCode(ctx context.Context, params *cip.ResendConfirmationCodeInput, optFns ...func(*cip.Options)) (*cip.ResendConfirmationCodeOutput, error)
	InitiateAuth(ctx context.Context, params *cip.InitiateAuthInput, optFns ...func(*cip.Options)) (*cip.InitiateAuthOutput, error)
	ForgotPassword(ctx context.Context, params *cip.ForgotPasswordInput, optFns ...func(*cip.Options)) (*cip.ForgotPasswordOutput, error)
	ConfirmForgotPassword(ctx context.Context, params *cip.ConfirmForgotPasswordInput, optFns ...func(*cip.Options)) (*cip.ConfirmForgotPasswordOutput, error)
}

// Client implements ports.CognitoUserPool via the Cognito app client (no IAM user required).
type Client struct {
	api      API
	clientID string
}

// AttemptTimeout bounds one HTTP attempt to Cognito; MaxAttempts bounds the
// SDK's retries of throttling and 5xx answers (the SDK default is 3).
const (
	AttemptTimeout = 5 * time.Second
	MaxAttempts    = 2
)

// NewClient builds a Cognito client with anonymous credentials for public SignUp/Confirm APIs.
func NewClient(ctx context.Context, region, clientID string) (*Client, error) {
	if region == "" {
		return nil, fmt.Errorf("cognito: region is required")
	}
	if clientID == "" {
		return nil, fmt.Errorf("cognito: client id is required")
	}
	cfg, err := awsconfig.LoadDefaultConfig(ctx,
		awsconfig.WithRegion(region),
		awsconfig.WithCredentialsProvider(aws.AnonymousCredentials{}),
		// Bounded: a slow Cognito must not hold login/register requests open.
		// Worst case ≈ AttemptTimeout × MaxAttempts plus the SDK backoff.
		awsconfig.WithHTTPClient(awshttp.NewBuildableClient().WithTimeout(AttemptTimeout)),
		awsconfig.WithRetryMaxAttempts(MaxAttempts),
	)
	if err != nil {
		return nil, fmt.Errorf("cognito: load aws config: %w", err)
	}
	return &Client{
		api:      cip.NewFromConfig(cfg),
		clientID: clientID,
	}, nil
}

// NewClientWithAPI constructs a Client with an injected API (tests).
func NewClientWithAPI(api API, clientID string) *Client {
	return &Client{api: api, clientID: clientID}
}

// SignUp registers email+password; Cognito emails the verification code.
func (c *Client) SignUp(ctx context.Context, email, password string) (ports.SignUpResult, error) {
	out, err := c.api.SignUp(ctx, &cip.SignUpInput{
		ClientId: aws.String(c.clientID),
		Username: aws.String(email),
		Password: aws.String(password),
		UserAttributes: []types.AttributeType{
			{Name: aws.String("email"), Value: aws.String(email)},
		},
	})
	if err != nil {
		return ports.SignUpResult{}, MapAPIError(err)
	}
	res := ports.SignUpResult{UserConfirmed: out.UserConfirmed}
	if out.UserSub != nil {
		res.UserSub = *out.UserSub
	}
	return res, nil
}

// ConfirmSignUp completes email verification with the code Cognito sent.
func (c *Client) ConfirmSignUp(ctx context.Context, email, code string) error {
	_, err := c.api.ConfirmSignUp(ctx, &cip.ConfirmSignUpInput{
		ClientId:         aws.String(c.clientID),
		Username:         aws.String(email),
		ConfirmationCode: aws.String(code),
	})
	if err != nil {
		return MapAPIError(err)
	}
	return nil
}

// ResendConfirmationCode asks Cognito to email a new verification code.
func (c *Client) ResendConfirmationCode(ctx context.Context, email string) error {
	_, err := c.api.ResendConfirmationCode(ctx, &cip.ResendConfirmationCodeInput{
		ClientId: aws.String(c.clientID),
		Username: aws.String(email),
	})
	if err != nil {
		return MapAPIError(err)
	}
	return nil
}

// InitiatePasswordAuth performs USER_PASSWORD_AUTH (requires App Client ALLOW_USER_PASSWORD_AUTH).
func (c *Client) InitiatePasswordAuth(ctx context.Context, email, password string) (ports.AuthTokens, error) {
	out, err := c.api.InitiateAuth(ctx, &cip.InitiateAuthInput{
		AuthFlow: types.AuthFlowTypeUserPasswordAuth,
		ClientId: aws.String(c.clientID),
		AuthParameters: map[string]string{
			"USERNAME": email,
			"PASSWORD": password,
		},
	})
	if err != nil {
		return ports.AuthTokens{}, MapAPIError(err)
	}
	if out.AuthenticationResult == nil {
		return ports.AuthTokens{}, ErrUnavailable
	}
	ar := out.AuthenticationResult
	tok := ports.AuthTokens{
		ExpiresIn: ar.ExpiresIn,
		TokenType: "Bearer",
	}
	if ar.AccessToken != nil {
		tok.AccessToken = *ar.AccessToken
	}
	if ar.IdToken != nil {
		tok.IDToken = *ar.IdToken
	}
	if ar.RefreshToken != nil {
		tok.RefreshToken = *ar.RefreshToken
	}
	if ar.TokenType != nil && *ar.TokenType != "" {
		tok.TokenType = *ar.TokenType
	}
	if tok.AccessToken == "" || tok.RefreshToken == "" {
		return ports.AuthTokens{}, ErrUnavailable
	}
	return tok, nil
}

// ForgotPassword starts Cognito password reset (emails a code).
func (c *Client) ForgotPassword(ctx context.Context, email string) error {
	_, err := c.api.ForgotPassword(ctx, &cip.ForgotPasswordInput{
		ClientId: aws.String(c.clientID),
		Username: aws.String(email),
	})
	if err != nil {
		return MapAPIError(err)
	}
	return nil
}

// ConfirmForgotPassword completes password reset with the emailed code.
func (c *Client) ConfirmForgotPassword(ctx context.Context, email, code, newPassword string) error {
	_, err := c.api.ConfirmForgotPassword(ctx, &cip.ConfirmForgotPasswordInput{
		ClientId:         aws.String(c.clientID),
		Username:         aws.String(email),
		ConfirmationCode: aws.String(code),
		Password:         aws.String(newPassword),
	})
	if err != nil {
		return MapAPIError(err)
	}
	return nil
}
