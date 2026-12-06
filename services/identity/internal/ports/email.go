package ports

import "context"

// Email code purposes for TransactionalEmail.SendCode.
const (
	EmailCodeVerify = "verify_email"
	EmailCodeReset  = "reset_password"
	// EmailNoticeAccountExists tells the owner that someone tried to register
	// their email again (no code; register answers as for a new account).
	EmailNoticeAccountExists = "account_exists"
)

// TransactionalEmail sends transactional messages (never log bodies, codes or passwords).
type TransactionalEmail interface {
	SendTempPassword(ctx context.Context, toEmail, tempPassword string) error
	// SendCode emails a one-time code; purpose is EmailCodeVerify or EmailCodeReset.
	SendCode(ctx context.Context, toEmail, purpose, code string) error
}
