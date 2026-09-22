package auth

import (
	"errors"
	"testing"
	"time"
)

func TestTokenManagerIssueAndVerifyToken(t *testing.T) {
	t.Parallel()

	manager, err := NewTokenManager("test-secret", time.Hour)
	if err != nil {
		t.Fatalf("NewTokenManager() returned error: %v", err)
	}

	now := time.Unix(1710000000, 0)
	manager.now = func() time.Time { return now }

	token, err := manager.IssueToken(42, "admin@example.com", "admin")
	if err != nil {
		t.Fatalf("IssueToken() returned error: %v", err)
	}

	claims, err := manager.VerifyToken(token)
	if err != nil {
		t.Fatalf("VerifyToken() returned error: %v", err)
	}

	if claims.Subject != "42" {
		t.Fatalf("expected subject 42, got %q", claims.Subject)
	}

	if claims.Email != "admin@example.com" {
		t.Fatalf("expected email to round-trip, got %q", claims.Email)
	}

	if claims.Role != "admin" {
		t.Fatalf("expected role admin, got %q", claims.Role)
	}
}

func TestTokenManagerRejectsExpiredToken(t *testing.T) {
	t.Parallel()

	manager, err := NewTokenManager("test-secret", time.Second)
	if err != nil {
		t.Fatalf("NewTokenManager() returned error: %v", err)
	}

	now := time.Unix(1710000000, 0)
	manager.now = func() time.Time { return now }

	token, err := manager.IssueToken(7, "user@example.com", "user")
	if err != nil {
		t.Fatalf("IssueToken() returned error: %v", err)
	}

	manager.now = func() time.Time { return now.Add(2 * time.Second) }

	_, err = manager.VerifyToken(token)
	if !errors.Is(err, ErrExpiredToken) {
		t.Fatalf("expected ErrExpiredToken, got %v", err)
	}
}
