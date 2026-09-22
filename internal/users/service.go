package users

import (
	"context"
	"errors"
	"fmt"
	"net/mail"
	"strings"

	"github.com/tdeshazo/interview-me/internal/auth"
)

type userStore interface {
	CreateUser(context.Context, CreateUserParams) (User, error)
	GetUserByEmail(context.Context, string) (User, error)
	ListUsers(context.Context) ([]User, error)
	UpsertAdminUser(context.Context, string, string) (User, error)
}

type tokenIssuer interface {
	IssueToken(userID int64, email string, role string) (string, error)
}

type Service struct {
	store  userStore
	tokens tokenIssuer
}

func NewService(store userStore, tokens tokenIssuer) (*Service, error) {
	if store == nil {
		return nil, ErrMissingStore
	}

	if tokens == nil {
		return nil, ErrMissingTokenManager
	}

	return &Service{
		store:  store,
		tokens: tokens,
	}, nil
}

func (service *Service) Register(ctx context.Context, email string, password string) (User, error) {
	normalizedEmail, err := normalizeEmail(email)
	if err != nil {
		return User{}, err
	}

	if password == "" {
		return User{}, ErrPasswordRequired
	}

	passwordHash, err := auth.HashPassword(password)
	if err != nil {
		return User{}, err
	}

	user, err := service.store.CreateUser(ctx, CreateUserParams{
		Email:        normalizedEmail,
		PasswordHash: passwordHash,
		Role:         RoleUser,
	})
	if err != nil {
		return User{}, err
	}

	return user, nil
}

func (service *Service) Login(ctx context.Context, email string, password string) (string, error) {
	normalizedEmail, err := normalizeEmail(email)
	if err != nil {
		return "", err
	}

	if password == "" {
		return "", ErrPasswordRequired
	}

	user, err := service.store.GetUserByEmail(ctx, normalizedEmail)
	if err != nil {
		if errors.Is(err, ErrUserNotFound) {
			return "", ErrInvalidCredentials
		}
		return "", err
	}

	if err := auth.VerifyPassword(password, user.PasswordHash); err != nil {
		if errors.Is(err, auth.ErrInvalidPassword) {
			return "", ErrInvalidCredentials
		}
		return "", err
	}

	token, err := service.tokens.IssueToken(user.ID, user.Email, user.Role)
	if err != nil {
		return "", fmt.Errorf("issue token: %w", err)
	}

	return token, nil
}

func (service *Service) BootstrapAdmin(ctx context.Context, email string, password string) (User, error) {
	normalizedEmail, err := normalizeEmail(email)
	if err != nil {
		return User{}, err
	}

	if password == "" {
		return User{}, ErrPasswordRequired
	}

	passwordHash, err := auth.HashPassword(password)
	if err != nil {
		return User{}, err
	}

	user, err := service.store.UpsertAdminUser(ctx, normalizedEmail, passwordHash)
	if err != nil {
		return User{}, err
	}

	return user, nil
}

func (service *Service) ListUsers(ctx context.Context) ([]User, error) {
	if service == nil {
		return nil, ErrMissingStore
	}

	users, err := service.store.ListUsers(ctx)
	if err != nil {
		return nil, err
	}

	return users, nil
}

func normalizeEmail(email string) (string, error) {
	normalizedEmail := strings.ToLower(strings.TrimSpace(email))
	if normalizedEmail == "" {
		return "", ErrEmailRequired
	}

	parsedAddress, err := mail.ParseAddress(normalizedEmail)
	if err != nil || parsedAddress.Address != normalizedEmail {
		return "", ErrInvalidEmail
	}

	return normalizedEmail, nil
}
