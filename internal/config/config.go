package config

import (
	"errors"
	"os"
	"strings"
)

const EmbeddingsServiceURLEnv = "EMBEDDINGS_SERVICE_URL"
const EmbeddingsRPCServerEnv = "EMBEDDINGS_RPC_SERVER"

var (
	ErrMissingEmbeddingsServiceURL = errors.New("missing embeddings service URL")
	ErrMissingEmbeddingsRPCServer  = errors.New("missing embeddings RPC server")
)

type Config struct {
	EmbeddingsServiceURL string
	EmbeddingsRPCServer  string
}

func Load() (Config, error) {
	embeddingsServiceURL := strings.TrimSpace(os.Getenv(EmbeddingsServiceURLEnv))
	if embeddingsServiceURL == "" {
		return Config{}, ErrMissingEmbeddingsServiceURL
	}

	embeddingsRPCServer := strings.TrimSpace(os.Getenv(EmbeddingsRPCServerEnv))
	if embeddingsRPCServer == "" {
		return Config{}, ErrMissingEmbeddingsRPCServer
	}

	return Config{
		EmbeddingsServiceURL: embeddingsServiceURL,
		EmbeddingsRPCServer:  embeddingsRPCServer,
	}, nil
}
