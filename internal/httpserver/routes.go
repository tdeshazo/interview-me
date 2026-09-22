package httpserver

import (
	"context"
	"net/http"

	"github.com/tdeshazo/interview-me/internal/auth"
	"github.com/tdeshazo/interview-me/internal/indexer"
	"github.com/tdeshazo/interview-me/internal/users"
)

type QuestionAnswerIngester interface {
	IngestQuestionAnswerPairs(context.Context, []indexer.QuestionAnswerPair) ([]indexer.IngestResult, error)
}

type HybridSearcher interface {
	HybridSearch(context.Context, indexer.HybridSearchRequest) (indexer.HybridSearchResult, error)
}

type UserAuthenticator interface {
	Register(context.Context, string, string) (users.User, error)
	Login(context.Context, string, string) (string, error)
	ListUsers(context.Context) ([]users.User, error)
}

type TokenVerifier interface {
	VerifyToken(string) (auth.Claims, error)
}

type HandlerOptions struct {
	Ingester      QuestionAnswerIngester
	Searcher      HybridSearcher
	UserAuth      UserAuthenticator
	TokenVerifier TokenVerifier
}

type apiHandler struct {
	ingester      QuestionAnswerIngester
	searcher      HybridSearcher
	userAuth      UserAuthenticator
	tokenVerifier TokenVerifier
}

func NewHandler(options HandlerOptions) http.Handler {
	handler := &apiHandler{
		ingester:      options.Ingester,
		searcher:      options.Searcher,
		userAuth:      options.UserAuth,
		tokenVerifier: options.TokenVerifier,
	}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /users/register", handler.handleRegister)
	mux.HandleFunc("POST /auth/login", handler.handleLogin)
	mux.HandleFunc("POST /search/hybrid", handler.handleHybridSearch)
	mux.Handle("GET /users", handler.requireAdmin(http.HandlerFunc(handler.handleListUsers)))
	mux.Handle("GET /healthz", handler.requireAdmin(http.HandlerFunc(handler.handleHealth)))
	mux.Handle("POST /ingest/question-answer-pairs", handler.requireAdmin(http.HandlerFunc(handler.handleIngestQuestionAnswerPairs)))
	return mux
}
