package cognito

import (
	"errors"
	"strings"

	"github.com/aws/aws-sdk-go-v2/service/cognitoidentityprovider/types"
)

// Sentinel errors mapped to HTTP by the application layer.
var (
	ErrEmailTaken       = errors.New("cognito: email already registered")
	ErrInvalidInput     = errors.New("cognito: invalid input")
	ErrInvalidCode      = errors.New("cognito: invalid or expired code")
	ErrUserNotFound     = errors.New("cognito: user not found")
	ErrNotAuthorized    = errors.New("cognito: not authorized")
	ErrUserNotConfirmed = errors.New("cognito: user not confirmed")
	ErrRateLimited      = errors.New("cognito: rate limited")
	ErrUnavailable      = errors.New("cognito: unavailable")
	ErrAlreadyConfirm   = errors.New("cognito: already confirmed")
)

// MapAPIError translates Cognito API errors into sentinel errors.
func MapAPIError(err error) error {
	if err == nil {
		return nil
	}

	var exists *types.UsernameExistsException
	if errors.As(err, &exists) {
		return ErrEmailTaken
	}
	var invPass *types.InvalidPasswordException
	if errors.As(err, &invPass) {
		return ErrInvalidInput
	}
	var invParam *types.InvalidParameterException
	if errors.As(err, &invParam) {
		return ErrInvalidInput
	}
	var codeMismatch *types.CodeMismatchException
	if errors.As(err, &codeMismatch) {
		return ErrInvalidCode
	}
	var expired *types.ExpiredCodeException
	if errors.As(err, &expired) {
		return ErrInvalidCode
	}
	var notFound *types.UserNotFoundException
	if errors.As(err, &notFound) {
		return ErrUserNotFound
	}
	var unconfirmed *types.UserNotConfirmedException
	if errors.As(err, &unconfirmed) {
		return ErrUserNotConfirmed
	}
	var notAuth *types.NotAuthorizedException
	if errors.As(err, &notAuth) {
		msg := ""
		if notAuth.Message != nil {
			msg = strings.ToLower(*notAuth.Message)
		}
		if strings.Contains(msg, "confirmed") {
			return ErrAlreadyConfirm
		}
		return ErrNotAuthorized
	}
	var limit *types.LimitExceededException
	if errors.As(err, &limit) {
		return ErrRateLimited
	}
	var tooMany *types.TooManyRequestsException
	if errors.As(err, &tooMany) {
		return ErrRateLimited
	}
	var tooManyFailed *types.TooManyFailedAttemptsException
	if errors.As(err, &tooManyFailed) {
		return ErrRateLimited
	}
	var codeDelivery *types.CodeDeliveryFailureException
	if errors.As(err, &codeDelivery) {
		return ErrUnavailable
	}
	var internal *types.InternalErrorException
	if errors.As(err, &internal) {
		return ErrUnavailable
	}

	return ErrUnavailable
}
