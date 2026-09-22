package config

import (
	"errors"
	"os"
	"strings"
)

const DatabaseURLEnv = "DATABASE_URL"
const EmbeddingsServiceURLEnv = "EMBEDDINGS_SERVICE_URL"
const EmbeddingsRPCServerEnv = "EMBEDDINGS_RPC_SERVER"
const HTTPAddrEnv = "HTTP_ADDR"
const JWTSecretEnv = "JWT_SECRET"
const BootstrapAdminEmailEnv = "BOOTSTRAP_ADMIN_EMAIL"
const BootstrapAdminPasswordEnv = "BOOTSTRAP_ADMIN_PASSWORD"

var (
	ErrMissingDatabaseURL          = errors.New("missing database URL")
	ErrMissingEmbeddingsServiceURL = errors.New("missing embeddings service URL")
	ErrMissingEmbeddingsRPCServer  = errors.New("missing embeddings RPC server")
	ErrMissingJWTSecret            = errors.New("missing JWT secret")
	ErrIncompleteBootstrapAdmin    = errors.New("bootstrap admin email and password must both be set")
)

type Config struct {
	DatabaseURL          string
	EmbeddingsServiceURL string
	EmbeddingsRPCServer  string
	HTTPAddr             string
	JWTSecret            string
	BootstrapAdminEmail  string
	BootstrapAdminPass   string
}

func Load() (Config, error) {
	databaseURL := strings.TrimSpace(os.Getenv(DatabaseURLEnv))
	if databaseURL == "" {
		return Config{}, ErrMissingDatabaseURL
	}

	embeddingsServiceURL := strings.TrimSpace(os.Getenv(EmbeddingsServiceURLEnv))
	if embeddingsServiceURL == "" {
		return Config{}, ErrMissingEmbeddingsServiceURL
	}

	embeddingsRPCServer := strings.TrimSpace(os.Getenv(EmbeddingsRPCServerEnv))
	if embeddingsRPCServer == "" {
		return Config{}, ErrMissingEmbeddingsRPCServer
	}

	httpAddr := strings.TrimSpace(os.Getenv(HTTPAddrEnv))
	if httpAddr == "" {
		httpAddr = ":8080"
	}

	jwtSecret := strings.TrimSpace(os.Getenv(JWTSecretEnv))
	if jwtSecret == "" {
		return Config{}, ErrMissingJWTSecret
	}

	bootstrapAdminEmail := strings.ToLower(strings.TrimSpace(os.Getenv(BootstrapAdminEmailEnv)))
	bootstrapAdminPass := os.Getenv(BootstrapAdminPasswordEnv)
	if (bootstrapAdminEmail == "") != (bootstrapAdminPass == "") {
		return Config{}, ErrIncompleteBootstrapAdmin
	}

	return Config{
		DatabaseURL:          databaseURL,
		EmbeddingsServiceURL: embeddingsServiceURL,
		EmbeddingsRPCServer:  embeddingsRPCServer,
		HTTPAddr:             httpAddr,
		JWTSecret:            jwtSecret,
		BootstrapAdminEmail:  bootstrapAdminEmail,
		BootstrapAdminPass:   bootstrapAdminPass,
	}, nil
}
