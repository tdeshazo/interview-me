package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/joho/godotenv"
	_ "github.com/lib/pq"

	"github.com/tdeshazo/interview-me/internal/auth"
	"github.com/tdeshazo/interview-me/internal/config"
	"github.com/tdeshazo/interview-me/internal/embeddings/pb"
	"github.com/tdeshazo/interview-me/internal/httpserver"
	"github.com/tdeshazo/interview-me/internal/indexer"
	"github.com/tdeshazo/interview-me/internal/users"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

const shutdownTimeout = 10 * time.Second
const tokenTTL = 24 * time.Hour

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	godotenv.Load()
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}

	db, err := sql.Open("postgres", cfg.DatabaseURL)
	if err != nil {
		return fmt.Errorf("open database: %w", err)
	}
	defer db.Close()

	if err := db.Ping(); err != nil {
		return fmt.Errorf("ping database: %w", err)
	}

	ingester, err := indexer.New(db)
	if err != nil {
		return fmt.Errorf("create ingester: %w", err)
	}

	connCtx, cancelConn := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancelConn()

	embeddingConnection, err := grpc.DialContext(
		connCtx,
		cfg.EmbeddingsRPCServer,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithBlock(),
	)
	if err != nil {
		return fmt.Errorf("dial embeddings gRPC service: %w", err)
	}
	defer embeddingConnection.Close()

	searcher, err := indexer.NewHybridSearcher(db, pb.NewEmbeddingServiceClient(embeddingConnection))
	if err != nil {
		return fmt.Errorf("create hybrid searcher: %w", err)
	}

	userStore, err := users.NewStore(db)
	if err != nil {
		return fmt.Errorf("create user store: %w", err)
	}

	tokenManager, err := auth.NewTokenManager(cfg.JWTSecret, tokenTTL)
	if err != nil {
		return fmt.Errorf("create token manager: %w", err)
	}

	userService, err := users.NewService(userStore, tokenManager)
	if err != nil {
		return fmt.Errorf("create user service: %w", err)
	}

	if cfg.BootstrapAdminEmail != "" {
		if _, err := userService.BootstrapAdmin(context.Background(), cfg.BootstrapAdminEmail, cfg.BootstrapAdminPass); err != nil {
			return fmt.Errorf("bootstrap admin user: %w", err)
		}
	}

	handler := httpserver.NewHandler(httpserver.HandlerOptions{
		Ingester:      ingester,
		Searcher:      searcher,
		UserAuth:      userService,
		TokenVerifier: tokenManager,
	})
	server := httpserver.NewServer(cfg.HTTPAddr, handler)

	serverErrors := make(chan error, 1)
	go func() {
		serverErrors <- server.ListenAndServe()
	}()

	log.Printf("listening on %s", server.Addr)

	shutdownSignals, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	select {
	case err := <-serverErrors:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return fmt.Errorf("serve http: %w", err)
	case <-shutdownSignals.Done():
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()

	if err := server.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("shutdown http server: %w", err)
	}

	if err := <-serverErrors; err != nil && !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("serve http: %w", err)
	}

	return nil
}
