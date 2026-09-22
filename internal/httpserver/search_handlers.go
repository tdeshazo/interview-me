package httpserver

import (
	"errors"
	"net/http"

	"github.com/tdeshazo/interview-me/internal/indexer"
)

const maxSearchRequestBytes int64 = 1 << 16

type hybridSearchRequest struct {
	Query          string `json:"query"`
	Limit          int    `json:"limit"`
	CandidateLimit int    `json:"candidate_limit"`
}

func (handler *apiHandler) handleHybridSearch(writer http.ResponseWriter, request *http.Request) {
	if handler.searcher == nil {
		writeError(writer, http.StatusServiceUnavailable, errors.New("search service unavailable"))
		return
	}

	request.Body = http.MaxBytesReader(writer, request.Body, maxSearchRequestBytes)
	defer request.Body.Close()

	var payload hybridSearchRequest
	if err := decodeJSON(request.Body, &payload); err != nil {
		writeError(writer, http.StatusBadRequest, err)
		return
	}

	result, err := handler.searcher.HybridSearch(request.Context(), indexer.HybridSearchRequest{
		Query:          payload.Query,
		Limit:          payload.Limit,
		CandidateLimit: payload.CandidateLimit,
	})
	if err != nil {
		switch {
		case errors.Is(err, indexer.ErrHybridSearchQueryRequired):
			writeError(writer, http.StatusBadRequest, err)
		case errors.Is(err, indexer.ErrMissingEmbeddingClient),
			errors.Is(err, indexer.ErrNoActiveEmbeddingModel),
			errors.Is(err, indexer.ErrEmbeddingModelMismatch),
			errors.Is(err, indexer.ErrEmbeddingDimensionsMismatch):
			writeError(writer, http.StatusServiceUnavailable, err)
		default:
			writeError(writer, http.StatusInternalServerError, errInternalServerError)
		}
		return
	}

	writeJSON(writer, http.StatusOK, result)
}
