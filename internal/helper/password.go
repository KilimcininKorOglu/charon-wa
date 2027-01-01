// internal/helper/password.go
package helper

import (
	"errors"
	"unicode/utf8"

	"golang.org/x/crypto/bcrypt"
)

const (
	minPasswordChars = 6
	maxPasswordBytes = 72 // bcrypt refuses more
)

// ErrPasswordLength is the refusal of a new password. Its text is for the user.
var ErrPasswordLength = errors.New("password must have at least 6 characters and at most 72 bytes")

// ValidateNewPassword checks the length of a password before it is stored.
func ValidateNewPassword(password string) error {
	if utf8.RuneCountInString(password) < minPasswordChars || len(password) > maxPasswordBytes {
		return ErrPasswordLength
	}
	return nil
}

// HashPassword generates a bcrypt hash from plain text password
// Cost factor is set to bcrypt.DefaultCost (10) for balance between security and performance
func HashPassword(password string) (string, error) {
	hashedBytes, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return "", err
	}
	return string(hashedBytes), nil
}

// VerifyPassword compares a bcrypt hashed password with plain text password
// Returns nil if password matches, error otherwise
func VerifyPassword(hashedPassword, password string) error {
	return bcrypt.CompareHashAndPassword([]byte(hashedPassword), []byte(password))
}
