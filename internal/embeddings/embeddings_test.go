package embeddings

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/tdeshazo/interview-me/internal/embeddings/pb"
	"google.golang.org/grpc"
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

func TestEmbedGRPC(t *testing.T) {
	t.Parallel()

	maxLength := 512

	client := embeddingServiceClientStub{
		embed: func(ctx context.Context, request *pb.EmbedRequest, options ...grpc.CallOption) (*pb.EmbedResponse, error) {
			if len(request.GetTexts()) != 2 {
				t.Fatalf("expected 2 texts, got %d", len(request.GetTexts()))
			}

			if request.Normalize == nil || !request.GetNormalize() {
				t.Fatalf("expected normalize true, got %v", request.Normalize)
			}

			if request.BatchSize == nil || request.GetBatchSize() != 32 {
				t.Fatalf("expected batch_size 32, got %v", request.BatchSize)
			}

			if request.MaxLength == nil || request.GetMaxLength() != 512 {
				t.Fatalf("expected max_length 512, got %v", request.MaxLength)
			}

			return &pb.EmbedResponse{
				Model: "all-MiniLM-L6-v2",
				Dim:   3,
				Embeddings: []*pb.Embedding{
					{Values: []float32{1, 2, 3}},
					{Values: []float32{4, 5, 6}},
				},
			}, nil
		},
	}

	response, err := EmbedGRPC(context.Background(), client, EmbedRequest{
		Texts:     []string{"hello", "world"},
		Normalize: true,
		BatchSize: 32,
		MaxLength: &maxLength,
	})
	if err != nil {
		t.Fatalf("EmbedGRPC returned unexpected error: %v", err)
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

func TestEmbedGRPCReturnsErrorWhenClientMissing(t *testing.T) {
	t.Parallel()

	_, err := EmbedGRPC(context.Background(), nil, EmbedRequest{Texts: []string{"hello"}})
	if !errors.Is(err, ErrMissingGRPCClient) {
		t.Fatalf("expected ErrMissingGRPCClient, got %v", err)
	}
}

func TestEmbedGRPCReturnsErrorWhenTextsMissing(t *testing.T) {
	t.Parallel()

	_, err := EmbedGRPC(context.Background(), embeddingServiceClientStub{}, EmbedRequest{})
	if !errors.Is(err, ErrMissingTexts) {
		t.Fatalf("expected ErrMissingTexts, got %v", err)
	}
}

func TestEmbedGRPCReturnsErrorWhenRPCFails(t *testing.T) {
	t.Parallel()

	client := embeddingServiceClientStub{
		embed: func(ctx context.Context, request *pb.EmbedRequest, options ...grpc.CallOption) (*pb.EmbedResponse, error) {
			return nil, errors.New("upstream failed")
		},
	}

	_, err := EmbedGRPC(context.Background(), client, EmbedRequest{Texts: []string{"hello"}})
	if err == nil {
		t.Fatal("expected error, got nil")
	}

	if !strings.Contains(err.Error(), "send embeddings gRPC request") {
		t.Fatalf("expected error to include gRPC request context, got %v", err)
	}

	if !strings.Contains(err.Error(), "upstream failed") {
		t.Fatalf("expected error to include upstream message, got %v", err)
	}
}

type embeddingServiceClientStub struct {
	embed func(ctx context.Context, request *pb.EmbedRequest, options ...grpc.CallOption) (*pb.EmbedResponse, error)
}

func (stub embeddingServiceClientStub) Health(ctx context.Context, request *pb.HealthRequest, options ...grpc.CallOption) (*pb.HealthResponse, error) {
	return &pb.HealthResponse{}, nil
}

func (stub embeddingServiceClientStub) Embed(ctx context.Context, request *pb.EmbedRequest, options ...grpc.CallOption) (*pb.EmbedResponse, error) {
	if stub.embed == nil {
		return &pb.EmbedResponse{}, nil
	}

	return stub.embed(ctx, request, options...)
}
