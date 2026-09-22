package auth

import (
	"errors"
	"fmt"
	"unicode/utf8"

	"github.com/alexedwards/argon2id"
)

const (
	MinPasswordLength = 12
)

var (
	ErrInvalidPassword  = errors.New("invalid password")
	ErrPasswordTooShort = fmt.Errorf("password must be at least %d characters", MinPasswordLength)
	passwordHashParams  = &argon2id.Params{
		Memory:      64 * 1024,
		Iterations:  3,
		Parallelism: 2,
		SaltLength:  16,
		KeyLength:   32,
	}
)

func HashPassword(password string) (string, error) {
	if utf8.RuneCountInString(password) < MinPasswordLength {
		return "", ErrPasswordTooShort
	}

	hash, err := argon2id.CreateHash(password, passwordHashParams)
	if err != nil {
		return "", fmt.Errorf("create password hash: %w", err)
	}

	return hash, nil
}

func VerifyPassword(password string, encodedHash string) error {
	match, err := argon2id.ComparePasswordAndHash(password, encodedHash)
	if err != nil {
		return fmt.Errorf("compare password and hash: %w", err)
	}

	if !match {
		return ErrInvalidPassword
	}

	return nil
}
