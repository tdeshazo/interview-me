package indexer

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/tdeshazo/interview-me/internal/database"
	"github.com/tdeshazo/interview-me/internal/embeddings"
	"github.com/tdeshazo/interview-me/internal/embeddings/pb"
)

const (
	defaultEmbeddingBatchSize = 16
	defaultEmbeddingProvider  = "grpc"
)

var ErrMissingEmbeddingClient = errors.New("missing embedding client")

type EmbeddingBackfillOptions struct {
	BatchSize      int
	Normalize      bool
	MaxLength      *int
	Provider       string
	DistanceMetric string
}

type EmbeddingBackfillResult struct {
	ModelID         int64
	ModelName       string
	Dimensions      int
	ProcessedChunks int
	InsertedEmbeds  int
	Normalized      bool
	DistanceMetric  string
}

func BackfillChunkEmbeddings(ctx context.Context, db *sql.DB, client pb.EmbeddingServiceClient, options EmbeddingBackfillOptions) (EmbeddingBackfillResult, error) {
	if db == nil {
		return EmbeddingBackfillResult{}, ErrMissingDatabase
	}

	if client == nil {
		return EmbeddingBackfillResult{}, ErrMissingEmbeddingClient
	}

	config := normalizeEmbeddingBackfillOptions(options)
	queries := database.New(db)

	health, err := client.Health(ctx, &pb.HealthRequest{})
	if err != nil {
		return EmbeddingBackfillResult{}, fmt.Errorf("health check embeddings service: %w", err)
	}

	if health != nil && !health.GetOk() {
		return EmbeddingBackfillResult{}, errors.New("embeddings service is not healthy")
	}

	firstChunk, err := queries.GetFirstRetrievalChunkForEmbeddingBackfill(ctx)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return EmbeddingBackfillResult{}, nil
		}

		return EmbeddingBackfillResult{}, fmt.Errorf("load first retrieval chunk: %w", err)
	}

	firstResponse, err := embeddings.EmbedGRPC(ctx, client, embeddings.EmbedRequest{
		Texts:     []string{firstChunk.SearchText},
		Normalize: config.Normalize,
		BatchSize: 1,
		MaxLength: config.MaxLength,
	})
	if err != nil {
		return EmbeddingBackfillResult{}, fmt.Errorf("embed first retrieval chunk: %w", err)
	}

	if len(firstResponse.Embeddings) != 1 {
		return EmbeddingBackfillResult{}, fmt.Errorf("expected 1 embedding for first chunk, got %d", len(firstResponse.Embeddings))
	}

	model, err := queries.UpsertEmbeddingModel(ctx, database.UpsertEmbeddingModelParams{
		Provider:            config.Provider,
		ModelName:           firstResponse.Model,
		Dimensions:          int32(firstResponse.Dim),
		DistanceMetric:      config.DistanceMetric,
		NormalizeEmbeddings: config.Normalize,
	})
	if err != nil {
		return EmbeddingBackfillResult{}, fmt.Errorf("upsert embedding model: %w", err)
	}

	if err := queries.UpsertChunkEmbedding(ctx, database.UpsertChunkEmbeddingParams{
		ChunkID:             firstChunk.ID,
		ModelID:             model.ID,
		Embedding:           vectorLiteral(firstResponse.Embeddings[0]),
		EmbeddingDimensions: int32(firstResponse.Dim),
	}); err != nil {
		return EmbeddingBackfillResult{}, fmt.Errorf("upsert embedding for first chunk %d: %w", firstChunk.ID, err)
	}

	result := EmbeddingBackfillResult{
		ModelID:         model.ID,
		ModelName:       model.ModelName,
		Dimensions:      int(model.Dimensions),
		ProcessedChunks: 1,
		InsertedEmbeds:  1,
		Normalized:      config.Normalize,
		DistanceMetric:  config.DistanceMetric,
	}

	for {
		missingChunks, err := queries.ListRetrievalChunksMissingEmbedding(ctx, database.ListRetrievalChunksMissingEmbeddingParams{
			ModelID:    model.ID,
			LimitCount: int32(config.BatchSize),
		})
		if err != nil {
			return result, fmt.Errorf("list retrieval chunks missing embeddings: %w", err)
		}

		if len(missingChunks) == 0 {
			break
		}

		texts := make([]string, len(missingChunks))
		for index, chunk := range missingChunks {
			texts[index] = chunk.SearchText
		}

		embedCtx, cancel := context.WithTimeout(ctx, 2*time.Minute)
		response, err := embeddings.EmbedGRPC(embedCtx, client, embeddings.EmbedRequest{
			Texts:     texts,
			Normalize: config.Normalize,
			BatchSize: config.BatchSize,
			MaxLength: config.MaxLength,
		})
		cancel()
		if err != nil {
			return result, fmt.Errorf("embed retrieval chunks: %w", err)
		}

		if response.Dim != result.Dimensions {
			return result, fmt.Errorf("embedding dimension changed from %d to %d", result.Dimensions, response.Dim)
		}

		if len(response.Embeddings) != len(missingChunks) {
			return result, fmt.Errorf("expected %d embeddings, got %d", len(missingChunks), len(response.Embeddings))
		}

		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			return result, fmt.Errorf("begin embedding backfill transaction: %w", err)
		}

		txQueries := database.New(tx)
		for index, chunk := range missingChunks {
			if err := txQueries.UpsertChunkEmbedding(ctx, database.UpsertChunkEmbeddingParams{
				ChunkID:             chunk.ID,
				ModelID:             model.ID,
				Embedding:           vectorLiteral(response.Embeddings[index]),
				EmbeddingDimensions: int32(response.Dim),
			}); err != nil {
				_ = tx.Rollback()
				return result, fmt.Errorf("upsert chunk embedding for chunk %d: %w", chunk.ID, err)
			}
		}

		if err := tx.Commit(); err != nil {
			return result, fmt.Errorf("commit embedding backfill transaction: %w", err)
		}

		result.ProcessedChunks += len(missingChunks)
		result.InsertedEmbeds += len(missingChunks)
	}

	return result, nil
}

func normalizeEmbeddingBackfillOptions(options EmbeddingBackfillOptions) EmbeddingBackfillOptions {
	if options.BatchSize <= 0 {
		options.BatchSize = defaultEmbeddingBatchSize
	}

	if strings.TrimSpace(options.Provider) == "" {
		options.Provider = defaultEmbeddingProvider
	}

	if strings.TrimSpace(options.DistanceMetric) == "" {
		options.DistanceMetric = "cosine"
	}

	return options
}

func vectorLiteral(values []float32) string {
	if len(values) == 0 {
		return "[]"
	}

	parts := make([]string, len(values))
	for index, value := range values {
		parts[index] = strconv.FormatFloat(float64(value), 'f', -1, 32)
	}

	return "[" + strings.Join(parts, ",") + "]"
}
