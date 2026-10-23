package httpserver

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/tdeshazo/interview-me/internal/auth"
	"github.com/tdeshazo/interview-me/internal/indexer"
	"github.com/tdeshazo/interview-me/internal/users"
)

func TestHandleRegisterUser(t *testing.T) {
	t.Parallel()

	handler, _ := newTestHandler(t, &ingesterStub{}, nil)
	request := httptest.NewRequest(http.MethodPost, "/users/register", strings.NewReader(`{"email":"Person@Example.com","password":"correct horse battery"}`))
	recorder := httptest.NewRecorder()

	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusCreated {
		t.Fatalf("expected status %d, got %d", http.StatusCreated, recorder.Code)
	}

	var response userResponse
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode response: %v", err)
	}

	if response.Email != "person@example.com" {
		t.Fatalf("expected normalized email, got %q", response.Email)
	}

	if response.Role != users.RoleUser {
		t.Fatalf("expected role %q, got %q", users.RoleUser, response.Role)
	}
}

func TestHandleLoginReturnsJWT(t *testing.T) {
	t.Parallel()

	handler, userService := newTestHandler(t, &ingesterStub{}, nil)
	if _, err := userService.Register(context.Background(), "person@example.com", "correct horse battery"); err != nil {
		t.Fatalf("Register() returned error: %v", err)
	}

	request := httptest.NewRequest(http.MethodPost, "/auth/login", strings.NewReader(`{"email":"person@example.com","password":"correct horse battery"}`))
	recorder := httptest.NewRecorder()

	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d", http.StatusOK, recorder.Code)
	}

	var response loginResponse
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode response: %v", err)
	}

	if response.Token == "" {
		t.Fatal("expected token in login response")
	}
}

func TestHandleHybridSearchReturnsResults(t *testing.T) {
	t.Parallel()

	searcher := &searcherStub{
		result: indexer.HybridSearchResult{
			ModelID:   3,
			ModelName: "bge-small-en-v1.5",
			Status:    indexer.SearchStatusNeedsEvidence,
			Items: []indexer.HybridSearchItem{
				{
					ChunkID:        11,
					ConversationID: 7,
					SourceItemID:   99,
					ChunkKind:      "answer",
					SpeakerRole:    "assistant",
					Question:       "Tell me about yourself",
					Answer:         "I build backend systems.",
					ChunkText:      "I build backend systems.",
					HybridScore:    0.031,
				},
			},
		},
	}
	handler, _ := newTestHandler(t, &ingesterStub{}, searcher)
	request := httptest.NewRequest(http.MethodPost, "/search/hybrid", strings.NewReader(`{"query":"tell me about yourself","limit":3}`))
	recorder := httptest.NewRecorder()

	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d", http.StatusOK, recorder.Code)
	}

	if searcher.request.Query != "tell me about yourself" {
		t.Fatalf("expected query to be forwarded, got %q", searcher.request.Query)
	}

	if searcher.request.Limit != 3 {
		t.Fatalf("expected limit 3, got %d", searcher.request.Limit)
	}

	var response indexer.HybridSearchResult
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode response: %v", err)
	}

	if response.ModelName != "bge-small-en-v1.5" {
		t.Fatalf("expected model name to round-trip, got %q", response.ModelName)
	}
	if response.Status != indexer.SearchStatusNeedsEvidence {
		t.Fatalf("expected search status to round-trip, got %q", response.Status)
	}

	if len(response.Items) != 1 || response.Items[0].ConversationID != 7 {
		t.Fatalf("unexpected search response: %+v", response.Items)
	}
}

func TestHandleHybridSearchRejectsEmptyQuery(t *testing.T) {
	t.Parallel()

	searcher := &searcherStub{err: indexer.ErrHybridSearchQueryRequired}
	handler, _ := newTestHandler(t, &ingesterStub{}, searcher)
	request := httptest.NewRequest(http.MethodPost, "/search/hybrid", strings.NewReader(`{"query":"   "}`))
	recorder := httptest.NewRecorder()

	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("expected status %d, got %d", http.StatusBadRequest, recorder.Code)
	}
}

func TestHealthRejectsMissingAuthorization(t *testing.T) {
	t.Parallel()

	handler, _ := newTestHandler(t, &ingesterStub{}, nil)
	request := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	recorder := httptest.NewRecorder()

	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("expected status %d, got %d", http.StatusUnauthorized, recorder.Code)
	}
}

func TestListUsersRequiresAdmin(t *testing.T) {
	t.Parallel()

	handler, userService := newTestHandler(t, &ingesterStub{}, nil)
	if _, err := userService.Register(context.Background(), "person@example.com", "correct horse battery"); err != nil {
		t.Fatalf("Register() returned error: %v", err)
	}

	token, err := userService.Login(context.Background(), "person@example.com", "correct horse battery")
	if err != nil {
		t.Fatalf("Login() returned error: %v", err)
	}

	request := authorizedRequest(http.MethodGet, "/users", "", token)
	recorder := httptest.NewRecorder()

	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusForbidden {
		t.Fatalf("expected status %d, got %d", http.StatusForbidden, recorder.Code)
	}
}

func TestListUsersAllowsAdmin(t *testing.T) {
	t.Parallel()

	handler, userService := newTestHandler(t, &ingesterStub{}, nil)
	if _, err := userService.BootstrapAdmin(context.Background(), "admin@example.com", "correct horse battery"); err != nil {
		t.Fatalf("BootstrapAdmin() returned error: %v", err)
	}
	if _, err := userService.Register(context.Background(), "person@example.com", "correct horse battery"); err != nil {
		t.Fatalf("Register() returned error: %v", err)
	}

	token, err := userService.Login(context.Background(), "admin@example.com", "correct horse battery")
	if err != nil {
		t.Fatalf("Login() returned error: %v", err)
	}

	request := authorizedRequest(http.MethodGet, "/users", "", token)
	recorder := httptest.NewRecorder()

	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d", http.StatusOK, recorder.Code)
	}

	var response usersResponse
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode response: %v", err)
	}

	if len(response.Items) != 2 {
		t.Fatalf("expected 2 users, got %d", len(response.Items))
	}

	if response.Items[0].Email != "admin@example.com" {
		t.Fatalf("expected first user admin@example.com, got %q", response.Items[0].Email)
	}

	if response.Items[1].Email != "person@example.com" {
		t.Fatalf("expected second user person@example.com, got %q", response.Items[1].Email)
	}
}

func TestHealthRejectsNonAdminUser(t *testing.T) {
	t.Parallel()

	handler, userService := newTestHandler(t, &ingesterStub{}, nil)
	if _, err := userService.Register(context.Background(), "person@example.com", "correct horse battery"); err != nil {
		t.Fatalf("Register() returned error: %v", err)
	}

	token, err := userService.Login(context.Background(), "person@example.com", "correct horse battery")
	if err != nil {
		t.Fatalf("Login() returned error: %v", err)
	}

	request := authorizedRequest(http.MethodGet, "/healthz", "", token)
	recorder := httptest.NewRecorder()

	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusForbidden {
		t.Fatalf("expected status %d, got %d", http.StatusForbidden, recorder.Code)
	}
}

func TestHandleIngestQuestionAnswerPairsRequiresAdmin(t *testing.T) {
	t.Parallel()

	handler, userService := newTestHandler(t, &ingesterStub{}, nil)
	if _, err := userService.Register(context.Background(), "person@example.com", "correct horse battery"); err != nil {
		t.Fatalf("Register() returned error: %v", err)
	}

	token, err := userService.Login(context.Background(), "person@example.com", "correct horse battery")
	if err != nil {
		t.Fatalf("Login() returned error: %v", err)
	}

	request := authorizedRequest(http.MethodPost, "/ingest/question-answer-pairs", `[{"id":7,"question":"Tell me about yourself","answer":"I build backend systems."}]`, token)
	recorder := httptest.NewRecorder()

	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusForbidden {
		t.Fatalf("expected status %d, got %d", http.StatusForbidden, recorder.Code)
	}
}

func TestHandleIngestQuestionAnswerPairsAllowsAdmin(t *testing.T) {
	t.Parallel()

	ingester := &ingesterStub{
		results: []indexer.IngestResult{
			{
				ConversationID: 101,
				SourceItemID:   7,
				ChunkCount:     3,
			},
		},
	}
	handler, userService := newTestHandler(t, ingester, nil)
	if _, err := userService.BootstrapAdmin(context.Background(), "admin@example.com", "correct horse battery"); err != nil {
		t.Fatalf("BootstrapAdmin() returned error: %v", err)
	}

	token, err := userService.Login(context.Background(), "admin@example.com", "correct horse battery")
	if err != nil {
		t.Fatalf("Login() returned error: %v", err)
	}

	request := authorizedRequest(http.MethodPost, "/ingest/question-answer-pairs", `[{"id":7,"question":"Tell me about yourself","answer":"I build backend systems."}]`, token)
	recorder := httptest.NewRecorder()

	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d", http.StatusOK, recorder.Code)
	}

	if len(ingester.pairs) != 1 {
		t.Fatalf("expected 1 ingested pair, got %d", len(ingester.pairs))
	}

	if ingester.pairs[0].ID != 7 {
		t.Fatalf("expected source item ID 7, got %d", ingester.pairs[0].ID)
	}

	var response ingestResponse
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode response: %v", err)
	}

	if len(response.Items) != 1 || response.Items[0].ChunkCount != 3 {
		t.Fatalf("unexpected response payload: %+v", response.Items)
	}
}

func TestHandleIngestQuestionAnswerPairsRejectsInvalidJSON(t *testing.T) {
	t.Parallel()

	handler, userService := newTestHandler(t, &ingesterStub{}, nil)
	if _, err := userService.BootstrapAdmin(context.Background(), "admin@example.com", "correct horse battery"); err != nil {
		t.Fatalf("BootstrapAdmin() returned error: %v", err)
	}

	token, err := userService.Login(context.Background(), "admin@example.com", "correct horse battery")
	if err != nil {
		t.Fatalf("Login() returned error: %v", err)
	}

	request := authorizedRequest(http.MethodPost, "/ingest/question-answer-pairs", `{"id":7}`, token)
	recorder := httptest.NewRecorder()

	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("expected status %d, got %d", http.StatusBadRequest, recorder.Code)
	}
}

type ingesterStub struct {
	pairs   []indexer.QuestionAnswerPair
	results []indexer.IngestResult
	err     error
}

func (stub *ingesterStub) IngestQuestionAnswerPairs(_ context.Context, pairs []indexer.QuestionAnswerPair) ([]indexer.IngestResult, error) {
	stub.pairs = append([]indexer.QuestionAnswerPair(nil), pairs...)
	return stub.results, stub.err
}

type searcherStub struct {
	request indexer.HybridSearchRequest
	result  indexer.HybridSearchResult
	err     error
}

func (stub *searcherStub) HybridSearch(_ context.Context, request indexer.HybridSearchRequest) (indexer.HybridSearchResult, error) {
	stub.request = request
	return stub.result, stub.err
}

type memoryUserStore struct {
	nextID int64
	users  map[string]users.User
}

func newTestHandler(t *testing.T, ingester QuestionAnswerIngester, searcher HybridSearcher) (http.Handler, *users.Service) {
	t.Helper()

	store := &memoryUserStore{
		nextID: 1,
		users:  make(map[string]users.User),
	}

	tokenManager, err := auth.NewTokenManager("test-secret", time.Hour)
	if err != nil {
		t.Fatalf("NewTokenManager() returned error: %v", err)
	}

	userService, err := users.NewService(store, tokenManager)
	if err != nil {
		t.Fatalf("NewService() returned error: %v", err)
	}

	handler := NewHandler(HandlerOptions{
		Ingester:      ingester,
		Searcher:      searcher,
		UserAuth:      userService,
		TokenVerifier: tokenManager,
	})

	return handler, userService
}

func authorizedRequest(method string, path string, body string, token string) *http.Request {
	request := httptest.NewRequest(method, path, strings.NewReader(body))
	request.Header.Set("Authorization", "Bearer "+token)
	return request
}

func (store *memoryUserStore) CreateUser(_ context.Context, params users.CreateUserParams) (users.User, error) {
	if _, exists := store.users[params.Email]; exists {
		return users.User{}, users.ErrDuplicateEmail
	}

	user := users.User{
		ID:           store.nextID,
		Email:        params.Email,
		PasswordHash: params.PasswordHash,
		Role:         params.Role,
		CreatedAt:    time.Unix(store.nextID, 0).UTC(),
		UpdatedAt:    time.Unix(store.nextID, 0).UTC(),
	}
	store.nextID++
	store.users[user.Email] = user

	return user, nil
}

func (store *memoryUserStore) GetUserByEmail(_ context.Context, email string) (users.User, error) {
	user, exists := store.users[email]
	if !exists {
		return users.User{}, users.ErrUserNotFound
	}

	return user, nil
}

func (store *memoryUserStore) ListUsers(_ context.Context) ([]users.User, error) {
	keys := make([]string, 0, len(store.users))
	for email := range store.users {
		keys = append(keys, email)
	}
	slices.Sort(keys)

	list := make([]users.User, 0, len(keys))
	for _, key := range keys {
		list = append(list, store.users[key])
	}

	return list, nil
}

func (store *memoryUserStore) UpsertAdminUser(_ context.Context, email string, passwordHash string) (users.User, error) {
	user, exists := store.users[email]
	if !exists {
		user = users.User{
			ID:        store.nextID,
			Email:     email,
			CreatedAt: time.Unix(store.nextID, 0).UTC(),
		}
		store.nextID++
	}

	user.PasswordHash = passwordHash
	user.Role = users.RoleAdmin
	user.UpdatedAt = time.Now().UTC()
	if user.CreatedAt.IsZero() {
		user.CreatedAt = user.UpdatedAt
	}
	store.users[email] = user

	return user, nil
}
