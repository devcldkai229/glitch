// Package mailtext holds the plain-text bodies of Identity's transactional mail,
// shared by every mail adapter (SMTP, Resend).
package mailtext

import "github.com/devcldkai229/glitch/services/identity/internal/ports"

// TempPassword is the mail sent after a confirmed password reset.
func TempPassword(tempPassword string) (subject, body string) {
	return "Your GLITCH temporary password",
		"Your temporary password is ready.\n\n" +
			"Use it to sign in, then change your password in Settings.\n\n" +
			"Temporary password: " + tempPassword + "\n\n" +
			"If you did not request this, contact support.\n"
}

// Code is the mail carrying a one-time code.
func Code(purpose, code string) (subject, body string) {
	if purpose == ports.EmailNoticeAccountExists {
		return "Someone tried to create a GLITCH account with your email",
			"Someone (maybe you) tried to create a GLITCH account with this email, but you already have one.\n\n" +
				"Sign in instead, or use \"Forgot password\" if you cannot remember it.\n\n" +
				"If this was not you, you can ignore this email: nothing was changed.\n"
	}
	if purpose == ports.EmailCodeReset {
		return "Your GLITCH password reset code",
			"Use this code to reset your GLITCH password:\n\n    " + code + "\n\n" +
				"It expires in 15 minutes. If you did not ask for a reset, ignore this email.\n"
	}
	return "Verify your GLITCH email",
		"Welcome to GLITCH. Your verification code is:\n\n    " + code + "\n\n" +
			"It expires in 15 minutes. If you did not create an account, ignore this email.\n"
}
