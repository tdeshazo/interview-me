package emeddings

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestEmbed(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.Method != http.MethodPost {
			t.Fatalf("expected method %q, got %q", http.MethodPost, request.Method)
		}

		if request.Header.Get("Content-Type") != "application/json" {
			t.Fatalf("expected Content-Type application/json, got %q", request.Header.Get("Content-Type"))
		}

		var embedRequest EmbedRequest
		if err := json.NewDecoder(request.Body).Decode(&embedRequest); err != nil {
			t.Fatalf("decode request body: %v", err)
		}

		if len(embedRequest.Texts) != 2 {
			t.Fatalf("expected 2 texts, got %d", len(embedRequest.Texts))
		}

		writer.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(writer).Encode(EmbedResponse{
			Model: "all-MiniLM-L6-v2",
			Dim:   3,
			Embeddings: [][]float32{
				{1, 2, 3},
				{4, 5, 6},
			},
		})
	}))
	defer server.Close()

	response, err := Embed(context.Background(), server.Client(), server.URL, EmbedRequest{
		Texts:     []string{"hello", "world"},
		Normalize: true,
		BatchSize: 32,
	})
	if err != nil {
		t.Fatalf("Embed returned unexpected error: %v", err)
	}

	if response.Model != "all-MiniLM-L6-v2" {
		t.Fatalf("expected model all-MiniLM-L6-v2, got %q", response.Model)
	}

	if response.Dim != 3 {
		t.Fatalf("expected dimension 3, got %d", response.Dim)
	}

	if len(response.Embeddings) != 2 {
		t.Fatalf("expected 2 embeddings, got %d", len(response.Embeddings))
	}
}

func TestEmbedReturnsErrorWhenServiceURLMissing(t *testing.T) {
	t.Parallel()

	_, err := Embed(context.Background(), nil, "", EmbedRequest{Texts: []string{"hello"}})
	if !errors.Is(err, ErrMissingServiceURL) {
		t.Fatalf("expected ErrMissingServiceURL, got %v", err)
	}
}

func TestEmbedReturnsErrorWhenTextsMissing(t *testing.T) {
	t.Parallel()

	_, err := Embed(context.Background(), nil, "http://example.com", EmbedRequest{})
	if !errors.Is(err, ErrMissingTexts) {
		t.Fatalf("expected ErrMissingTexts, got %v", err)
	}
}

func TestEmbedReturnsErrorWhenStatusIsNotSuccess(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.WriteHeader(http.StatusInternalServerError)
		_, _ = writer.Write([]byte("upstream failed"))
	}))
	defer server.Close()

	_, err := Embed(context.Background(), server.Client(), server.URL, EmbedRequest{Texts: []string{"hello"}})
	if err == nil {
		t.Fatal("expected error, got nil")
	}

	if !strings.Contains(err.Error(), "500") {
		t.Fatalf("expected error to include status code, got %v", err)
	}

	if !strings.Contains(err.Error(), "upstream failed") {
		t.Fatalf("expected error to include response message, got %v", err)
	}
}
