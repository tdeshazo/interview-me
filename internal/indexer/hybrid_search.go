package indexer

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/tdeshazo/interview-me/internal/database"
	"github.com/tdeshazo/interview-me/internal/embeddings"
	"github.com/tdeshazo/interview-me/internal/embeddings/pb"
)

const (
	defaultHybridSearchLimit          = 5
	defaultHybridSearchCandidateLimit = 20
	defaultHybridSearchRRFK           = 60
	maxHybridSearchLimit              = 20
	maxHybridSearchCandidateLimit     = 100
	// Conservative cutoff for the current all-MiniLM-L6-v2 model. This only
	// rejects queries far from every semantic candidate; it is not an
	// answerability score.
	maxRelevantSemanticDistance = 0.75
)

type SearchStatus string

const (
	SearchStatusOutOfScope         SearchStatus = "out_of_scope"
	SearchStatusNeedsEvidence      SearchStatus = "needs_evidence_check"
	SearchStatusNoRelevantMaterial SearchStatus = "no_relevant_material"
	SearchStatusUncalibrated       SearchStatus = "uncalibrated_model"
)

var (
	ErrHybridSearchQueryRequired   = errors.New("search query is required")
	ErrNoActiveEmbeddingModel      = errors.New("no active embedding model")
	ErrEmbeddingModelMismatch      = errors.New("embeddings service model mismatch")
	ErrEmbeddingDimensionsMismatch = errors.New("embeddings service dimensions mismatch")
)

type HybridSearcher struct {
	db              *sql.DB
	embeddingClient pb.EmbeddingServiceClient
}

type HybridSearchRequest struct {
	Query          string `json:"query"`
	Limit          int    `json:"limit"`
	CandidateLimit int    `json:"candidate_limit"`
}

type HybridSearchResult struct {
	ModelID   int64              `json:"model_id"`
	ModelName string             `json:"model_name"`
	Status    SearchStatus       `json:"status"`
	Items     []HybridSearchItem `json:"items"`
}

type HybridSearchItem struct {
	ChunkID          int64   `json:"chunk_id"`
	ConversationID   int64   `json:"conversation_id"`
	SourceItemID     int64   `json:"source_item_id"`
	ChunkIndex       int32   `json:"chunk_index"`
	ChunkKind        string  `json:"chunk_kind"`
	SpeakerRole      string  `json:"speaker_role"`
	Question         string  `json:"question"`
	Answer           string  `json:"answer"`
	ChunkText        string  `json:"chunk_text"`
	LexicalRank      int32   `json:"lexical_rank"`
	SemanticRank     int32   `json:"semantic_rank"`
	LexicalScore     float64 `json:"lexical_score"`
	SemanticDistance float64 `json:"semantic_distance"`
	HybridScore      float64 `json:"hybrid_score"`
}

func NewHybridSearcher(db *sql.DB, embeddingClient pb.EmbeddingServiceClient) (*HybridSearcher, error) {
	if db == nil {
		return nil, ErrMissingDatabase
	}

	if embeddingClient == nil {
		return nil, ErrMissingEmbeddingClient
	}

	return &HybridSearcher{
		db:              db,
		embeddingClient: embeddingClient,
	}, nil
}

func (searcher *HybridSearcher) HybridSearch(ctx context.Context, request HybridSearchRequest) (HybridSearchResult, error) {
	if searcher == nil || searcher.db == nil {
		return HybridSearchResult{}, ErrMissingDatabase
	}

	if searcher.embeddingClient == nil {
		return HybridSearchResult{}, ErrMissingEmbeddingClient
	}

	request = normalizeHybridSearchRequest(request)
	if request.Query == "" {
		return HybridSearchResult{}, ErrHybridSearchQueryRequired
	}
	if isClearlyOutOfScope(request.Query) {
		return HybridSearchResult{
			Status: SearchStatusOutOfScope,
			Items:  []HybridSearchItem{},
		}, nil
	}

	queries := database.New(searcher.db)

	model, err := queries.GetActiveEmbeddingModel(ctx)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return HybridSearchResult{}, ErrNoActiveEmbeddingModel
		}

		return HybridSearchResult{}, fmt.Errorf("load active embedding model: %w", err)
	}

	embedResponse, err := embeddings.EmbedGRPC(ctx, searcher.embeddingClient, embeddings.EmbedRequest{
		Texts:     []string{request.Query},
		Normalize: model.NormalizeEmbeddings,
		BatchSize: 1,
	})
	if err != nil {
		return HybridSearchResult{}, fmt.Errorf("embed hybrid search query: %w", err)
	}

	if len(embedResponse.Embeddings) != 1 {
		return HybridSearchResult{}, fmt.Errorf("expected 1 embedding for search query, got %d", len(embedResponse.Embeddings))
	}

	if strings.TrimSpace(embedResponse.Model) != strings.TrimSpace(model.ModelName) {
		return HybridSearchResult{}, fmt.Errorf("%w: active=%q query=%q", ErrEmbeddingModelMismatch, model.ModelName, embedResponse.Model)
	}

	if embedResponse.Dim != int(model.Dimensions) {
		return HybridSearchResult{}, fmt.Errorf("%w: active=%d query=%d", ErrEmbeddingDimensionsMismatch, model.Dimensions, embedResponse.Dim)
	}

	rows, err := queries.HybridSearchRetrievalChunks(ctx, database.HybridSearchRetrievalChunksParams{
		QueryText:      request.Query,
		QueryEmbedding: vectorLiteral(embedResponse.Embeddings[0]),
		ModelID:        model.ID,
		CandidateLimit: int32(request.CandidateLimit),
		RrfK:           float64(defaultHybridSearchRRFK),
		// Inspect enough fused results to include the nearest semantic hit,
		// even when many lexical/semantic overlaps rank ahead of it.
		LimitCount: int32(request.CandidateLimit),
	})
	if err != nil {
		return HybridSearchResult{}, fmt.Errorf("run hybrid search: %w", err)
	}

	items := make([]HybridSearchItem, 0, len(rows))
	for _, row := range rows {
		items = append(items, HybridSearchItem{
			ChunkID:          row.ChunkID,
			ConversationID:   row.ConversationID,
			SourceItemID:     row.SourceItemID,
			ChunkIndex:       row.ChunkIndex,
			ChunkKind:        row.ChunkKind,
			SpeakerRole:      row.SpeakerRole,
			Question:         row.QuestionText,
			Answer:           row.AnswerText,
			ChunkText:        row.ChunkText,
			LexicalRank:      row.LexicalRank,
			SemanticRank:     row.SemanticRank,
			LexicalScore:     row.LexicalScore,
			SemanticDistance: row.SemanticDistance,
			HybridScore:      row.HybridScore,
		})
	}

	status := classifySearchStatus(model.ModelName, items)
	if status == SearchStatusNoRelevantMaterial {
		items = items[:0]
	} else if len(items) > request.Limit {
		items = items[:request.Limit]
	}

	return HybridSearchResult{
		ModelID:   model.ID,
		ModelName: model.ModelName,
		Status:    status,
		Items:     items,
	}, nil
}

func classifySearchStatus(modelName string, items []HybridSearchItem) SearchStatus {
	if modelName != embeddingModelAllMiniLML6V2 {
		return SearchStatusUncalibrated
	}
	bestDistance := 2.0
	for _, item := range items {
		if item.SemanticRank > 0 && item.SemanticDistance < bestDistance {
			bestDistance = item.SemanticDistance
		}
	}
	if bestDistance > maxRelevantSemanticDistance {
		return SearchStatusNoRelevantMaterial
	}
	return SearchStatusNeedsEvidence
}

func normalizeHybridSearchRequest(request HybridSearchRequest) HybridSearchRequest {
	request.Query = strings.TrimSpace(request.Query)

	if request.Limit <= 0 {
		request.Limit = defaultHybridSearchLimit
	}
	if request.Limit > maxHybridSearchLimit {
		request.Limit = maxHybridSearchLimit
	}

	if request.CandidateLimit <= 0 {
		request.CandidateLimit = defaultHybridSearchCandidateLimit
	}
	if request.CandidateLimit < request.Limit {
		request.CandidateLimit = request.Limit
	}
	if request.CandidateLimit > maxHybridSearchCandidateLimit {
		request.CandidateLimit = maxHybridSearchCandidateLimit
	}

	return request
}
