package config

import (
	"errors"
	"os"
	"strings"
)

const EmbeddingsServiceURLEnv = "EMBEDDINGS_SERVICE_URL"

var ErrMissingEmbeddingsServiceURL = errors.New("missing embeddings service URL")

type Config struct {
	EmbeddingsServiceURL string
}

func Load() (Config, error) {
	embeddingsServiceURL := strings.TrimSpace(os.Getenv(EmbeddingsServiceURLEnv))
	if embeddingsServiceURL == "" {
		return Config{}, ErrMissingEmbeddingsServiceURL
	}

	return Config{
		EmbeddingsServiceURL: embeddingsServiceURL,
	}, nil
}
