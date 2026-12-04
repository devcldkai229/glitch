package ports

import "context"

// Email code purposes for TransactionalEmail.SendCode.
const (
	EmailCodeVerify = "verify_email"
	EmailCodeReset  = "reset_password"
)

// TransactionalEmail sends transactional messages (never log bodies, codes or passwords).
type TransactionalEmail interface {
	SendTempPassword(ctx context.Context, toEmail, tempPassword string) error
	// SendCode emails a one-time code; purpose is EmailCodeVerify or EmailCodeReset.
	SendCode(ctx context.Context, toEmail, purpose, code string) error
}
