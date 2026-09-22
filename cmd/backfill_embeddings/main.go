package main

import (
	"context"
	"database/sql"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	_ "github.com/lib/pq"

	"github.com/tdeshazo/interview-me/internal/embeddings/pb"
	"github.com/tdeshazo/interview-me/internal/indexer"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() error {
	var (
		databaseURL = flag.String("database-url", strings.TrimSpace(os.Getenv("DATABASE_URL")), "Postgres connection string")
		grpcTarget  = flag.String("grpc-target", strings.TrimSpace(os.Getenv("EMBEDDINGS_RPC_SERVER")), "embeddings gRPC host:port")
		batchSize   = flag.Int("batch-size", 16, "number of chunks to embed per request")
		normalize   = flag.Bool("normalize", true, "request normalized embeddings")
		provider    = flag.String("provider", "grpc", "embedding model provider label")
		maxLength   = flag.Int("max-length", 0, "optional max token length to pass to embedding service")
	)
	flag.Parse()

	if strings.TrimSpace(*databaseURL) == "" {
		return fmt.Errorf("database-url is required")
	}

	if strings.TrimSpace(*grpcTarget) == "" {
		return fmt.Errorf("grpc-target is required")
	}

	db, err := sql.Open("postgres", *databaseURL)
	if err != nil {
		return fmt.Errorf("open database: %w", err)
	}
	defer db.Close()

	pingCtx, cancelPing := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancelPing()
	if err := db.PingContext(pingCtx); err != nil {
		return fmt.Errorf("ping database: %w", err)
	}

	connCtx, cancelConn := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancelConn()
	connection, err := grpc.DialContext(
		connCtx,
		*grpcTarget,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithBlock(),
	)
	if err != nil {
		return fmt.Errorf("dial embeddings gRPC service: %w", err)
	}
	defer connection.Close()

	var optionalMaxLength *int
	if *maxLength > 0 {
		optionalMaxLength = maxLength
	}

	backfillCtx, cancelBackfill := context.WithTimeout(context.Background(), 60*time.Minute)
	defer cancelBackfill()

	result, err := indexer.BackfillChunkEmbeddings(
		backfillCtx,
		db,
		pb.NewEmbeddingServiceClient(connection),
		indexer.EmbeddingBackfillOptions{
			BatchSize: *batchSize,
			Normalize: *normalize,
			MaxLength: optionalMaxLength,
			Provider:  *provider,
		},
	)
	if err != nil {
		return err
	}

	fmt.Printf(
		"model_id=%d model=%s dim=%d processed_chunks=%d inserted_embeddings=%d normalized=%t distance_metric=%s\n",
		result.ModelID,
		result.ModelName,
		result.Dimensions,
		result.ProcessedChunks,
		result.InsertedEmbeds,
		result.Normalized,
		result.DistanceMetric,
	)

	return nil
}
