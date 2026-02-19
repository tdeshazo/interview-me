package config

import "testing"

func TestLoadReturnsEmbeddingsConfig(t *testing.T) {
	t.Setenv(EmbeddingsServiceURLEnv, "http://localhost:8000")
	t.Setenv(EmbeddingsRPCServerEnv, "localhost:50051")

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
}

func TestLoadReturnsErrorWhenEmbeddingsServiceURLIsMissing(t *testing.T) {
	t.Setenv(EmbeddingsServiceURLEnv, "")
	t.Setenv(EmbeddingsRPCServerEnv, "localhost:50051")

	_, err := Load()
	if err != ErrMissingEmbeddingsServiceURL {
		t.Fatalf("expected ErrMissingEmbeddingsServiceURL, got %v", err)
	}
}

func TestLoadReturnsErrorWhenEmbeddingsRPCServerIsMissing(t *testing.T) {
	t.Setenv(EmbeddingsServiceURLEnv, "http://localhost:8000")
	t.Setenv(EmbeddingsRPCServerEnv, "")

	_, err := Load()
	if err != ErrMissingEmbeddingsRPCServer {
		t.Fatalf("expected ErrMissingEmbeddingsRPCServer, got %v", err)
	}
}
