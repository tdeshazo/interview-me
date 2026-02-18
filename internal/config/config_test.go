package config

import "testing"

func TestLoadReturnsEmbeddingsServiceURL(t *testing.T) {
	t.Setenv(EmbeddingsServiceURLEnv, "http://localhost:8000")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() returned unexpected error: %v", err)
	}

	if cfg.EmbeddingsServiceURL != "http://localhost:8000" {
		t.Fatalf("expected embeddings service URL to be set from env, got %q", cfg.EmbeddingsServiceURL)
	}
}

func TestLoadReturnsErrorWhenEmbeddingsServiceURLIsMissing(t *testing.T) {
	t.Setenv(EmbeddingsServiceURLEnv, "")

	_, err := Load()
	if err != ErrMissingEmbeddingsServiceURL {
		t.Fatalf("expected ErrMissingEmbeddingsServiceURL, got %v", err)
	}
}
