package httpserver

import (
	"errors"
	"net/http"

	"github.com/tdeshazo/interview-me/internal/indexer"
)

const maxIngestRequestBytes int64 = 1 << 20

type ingestResponse struct {
	Items []indexer.IngestResult `json:"items"`
}

func (handler *apiHandler) handleIngestQuestionAnswerPairs(writer http.ResponseWriter, request *http.Request) {
	if handler.ingester == nil {
		writeError(writer, http.StatusInternalServerError, errors.New("ingester unavailable"))
		return
	}

	request.Body = http.MaxBytesReader(writer, request.Body, maxIngestRequestBytes)
	defer request.Body.Close()

	var pairs []indexer.QuestionAnswerPair
	if err := decodeJSON(request.Body, &pairs); err != nil {
		writeError(writer, http.StatusBadRequest, err)
		return
	}

	results, err := handler.ingester.IngestQuestionAnswerPairs(request.Context(), pairs)
	if err != nil {
		writeError(writer, http.StatusBadRequest, err)
		return
	}

	writeJSON(writer, http.StatusOK, ingestResponse{Items: results})
}
