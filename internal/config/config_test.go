package config

import "testing"

func TestLoadReturnsEmbeddingsConfig(t *testing.T) {
	t.Setenv(DatabaseURLEnv, "postgres://localhost/interview_me")
	t.Setenv(EmbeddingsServiceURLEnv, "http://localhost:8000")
	t.Setenv(EmbeddingsRPCServerEnv, "localhost:50051")
	t.Setenv(JWTSecretEnv, "super-secret")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() returned unexpected error: %v", err)
	}

	if cfg.EmbeddingsServiceURL != "http://localhost:8000" {
		t.Fatalf("expected embeddings service URL to be set from env, got %q", cfg.EmbeddingsServiceURL)
	}

	if cfg.EmbeddingsRPCServer != "localhost:50051" {
		t.Fatalf("expected embeddings RPC server to be set from env, got %q", cfg.EmbeddingsRPCServer)
	}

	if cfg.DatabaseURL != "postgres://localhost/interview_me" {
		t.Fatalf("expected database URL to be set from env, got %q", cfg.DatabaseURL)
	}

	if cfg.HTTPAddr != ":8080" {
		t.Fatalf("expected default HTTP addr to be :8080, got %q", cfg.HTTPAddr)
	}

	if cfg.JWTSecret != "super-secret" {
		t.Fatalf("expected JWT secret to be set from env, got %q", cfg.JWTSecret)
	}
}

func TestLoadReturnsErrorWhenDatabaseURLIsMissing(t *testing.T) {
	t.Setenv(DatabaseURLEnv, "")
	t.Setenv(EmbeddingsServiceURLEnv, "http://localhost:8000")
	t.Setenv(EmbeddingsRPCServerEnv, "localhost:50051")
	t.Setenv(JWTSecretEnv, "super-secret")

	_, err := Load()
	if err != ErrMissingDatabaseURL {
		t.Fatalf("expected ErrMissingDatabaseURL, got %v", err)
	}
}

func TestLoadReturnsErrorWhenEmbeddingsServiceURLIsMissing(t *testing.T) {
	t.Setenv(DatabaseURLEnv, "postgres://localhost/interview_me")
	t.Setenv(EmbeddingsServiceURLEnv, "")
	t.Setenv(EmbeddingsRPCServerEnv, "localhost:50051")
	t.Setenv(JWTSecretEnv, "super-secret")

	_, err := Load()
	if err != ErrMissingEmbeddingsServiceURL {
		t.Fatalf("expected ErrMissingEmbeddingsServiceURL, got %v", err)
	}
}

func TestLoadReturnsErrorWhenEmbeddingsRPCServerIsMissing(t *testing.T) {
	t.Setenv(DatabaseURLEnv, "postgres://localhost/interview_me")
	t.Setenv(EmbeddingsServiceURLEnv, "http://localhost:8000")
	t.Setenv(EmbeddingsRPCServerEnv, "")
	t.Setenv(JWTSecretEnv, "super-secret")

	_, err := Load()
	if err != ErrMissingEmbeddingsRPCServer {
		t.Fatalf("expected ErrMissingEmbeddingsRPCServer, got %v", err)
	}
}

func TestLoadReturnsErrorWhenJWTSecretIsMissing(t *testing.T) {
	t.Setenv(DatabaseURLEnv, "postgres://localhost/interview_me")
	t.Setenv(EmbeddingsServiceURLEnv, "http://localhost:8000")
	t.Setenv(EmbeddingsRPCServerEnv, "localhost:50051")
	t.Setenv(JWTSecretEnv, "")

	_, err := Load()
	if err != ErrMissingJWTSecret {
		t.Fatalf("expected ErrMissingJWTSecret, got %v", err)
	}
}

func TestLoadReturnsErrorWhenBootstrapAdminConfigIsIncomplete(t *testing.T) {
	t.Setenv(DatabaseURLEnv, "postgres://localhost/interview_me")
	t.Setenv(EmbeddingsServiceURLEnv, "http://localhost:8000")
	t.Setenv(EmbeddingsRPCServerEnv, "localhost:50051")
	t.Setenv(JWTSecretEnv, "super-secret")
	t.Setenv(BootstrapAdminEmailEnv, "admin@example.com")
	t.Setenv(BootstrapAdminPasswordEnv, "")

	_, err := Load()
	if err != ErrIncompleteBootstrapAdmin {
		t.Fatalf("expected ErrIncompleteBootstrapAdmin, got %v", err)
	}
}
