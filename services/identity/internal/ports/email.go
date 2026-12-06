package ports

import "context"

// Email code purposes for TransactionalEmail.SendCode.
const (
	EmailCodeVerify = "verify_email"
	EmailCodeReset  = "reset_password"
	// EmailNoticeAccountExists tells the owner that someone tried to register
	// their email again (no code; register answers as for a new account).
	EmailNoticeAccountExists = "account_exists"
	// EmailNoticePasswordChanged confirms a password reset to the owner.
	EmailNoticePasswordChanged = "password_changed"
)

// TransactionalEmail sends transactional messages (never log bodies, codes or passwords).
// No message ever carries a password.
type TransactionalEmail interface {
	// SendCode emails a one-time code; purpose is EmailCodeVerify or EmailCodeReset.
	SendCode(ctx context.Context, toEmail, purpose, code string) error
	// SendNotice emails a fixed notice without a secret (EmailNotice*).
	SendNotice(ctx context.Context, toEmail, notice string) error
}
