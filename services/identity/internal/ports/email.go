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

// Staff mail kinds for StaffMailer.SendStaffTicket.
const (
	StaffMailInvite   = "invite"
	StaffMailMFAReset = "mfa_reset"
)

// StaffMailer delivers a staff ticket to the staff member themselves. The
// operator who asked for it never sees it (four eyes would be worth nothing
// if the requester could enrol the account).
type StaffMailer interface {
	SendStaffTicket(ctx context.Context, toEmail, kind, ticket string) error
}
