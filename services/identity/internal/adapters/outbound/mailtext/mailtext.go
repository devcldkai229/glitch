// Package mailtext holds the plain-text bodies of Identity's transactional mail,
// shared by every mail adapter (SMTP, Resend). No message carries a password.
package mailtext

import (
	"errors"

	"github.com/devcldkai229/glitch/services/identity/internal/ports"
)

// ErrUnknownNotice is returned by Notice for a kind it has no text for.
var ErrUnknownNotice = errors.New("mailtext: unknown notice")

// Notice is a fixed message without any secret.
func Notice(kind string) (subject, body string, err error) {
	switch kind {
	case ports.EmailNoticeAccountExists:
		return "Someone tried to create a GLITCH account with your email",
			"Someone (maybe you) tried to create a GLITCH account with this email, but you already have one.\n\n" +
				"Sign in instead, or use \"Forgot password\" if you cannot remember it.\n\n" +
				"If this was not you, you can ignore this email: nothing was changed.\n", nil
	case ports.EmailNoticePasswordChanged:
		return "Your GLITCH password was changed",
			"The password of your GLITCH account was just reset, and every device was signed out.\n\n" +
				"If this was not you, reset your password again right away with \"Forgot password\".\n", nil
	}
	return "", "", ErrUnknownNotice
}

// Code is the mail carrying a one-time code.
func Code(purpose, code string) (subject, body string) {
	if purpose == ports.EmailCodeReset {
		return "Your GLITCH password reset code",
			"Use this code to reset your GLITCH password:\n\n    " + code + "\n\n" +
				"It expires in 15 minutes. If you did not ask for a reset, ignore this email.\n"
	}
	return "Verify your GLITCH email",
		"Welcome to GLITCH. Your verification code is:\n\n    " + code + "\n\n" +
			"It expires in 15 minutes. If you did not create an account, ignore this email.\n"
}

// StaffTicket is the mail carrying a staff invitation or MFA reset ticket.
func StaffTicket(kind, ticket string) (subject, body string) {
	if kind == ports.StaffMailMFAReset {
		return "Your GLITCH Operations sign-in was reset",
			"Two GLITCH operators reset the second factor of your staff account, and every session was ended.\n\n" +
				"Use this ticket together with your current password to set up a new authenticator:\n\n    " + ticket + "\n\n" +
				"It expires in 24 hours. Never give it to anyone, operators included. If you did not ask for a reset, report it to security.\n"
	}
	return "You are invited to GLITCH Operations",
		"You were invited to a GLITCH staff account. Use this ticket to choose a password and set up an authenticator:\n\n    " + ticket + "\n\n" +
			"It expires in 72 hours. Never give it to anyone, the person who invited you included.\n"
}
