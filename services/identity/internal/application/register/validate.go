package register

import (
	"net/mail"
	"strings"
	"unicode"
)

// ValidateEmail checks a non-empty email shape (Cognito username = email).
func ValidateEmail(email string) bool {
	email = strings.TrimSpace(email)
	if email == "" || len(email) > 256 {
		return false
	}
	addr, err := mail.ParseAddress(email)
	if err != nil {
		return false
	}
	return addr.Address == email
}

// ValidatePassword enforces the Cognito pool policy used in live/dev (Lite).
// minimum_length=12, require upper, lower, number; symbols not required.
func ValidatePassword(password string) bool {
	if len(password) < 12 || len(password) > 256 {
		return false
	}
	var upper, lower, digit bool
	for _, r := range password {
		switch {
		case unicode.IsUpper(r):
			upper = true
		case unicode.IsLower(r):
			lower = true
		case unicode.IsDigit(r):
			digit = true
		}
	}
	return upper && lower && digit
}
