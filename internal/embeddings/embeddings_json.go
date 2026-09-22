package embeddings

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

var (
	ErrMissingServiceURL = errors.New("missing embeddings service URL")
	ErrMissingTexts      = errors.New("embed request requires at least one text")
)

type EmbedRequest struct {
	Texts     []string `json:"texts"`
	Normalize bool     `json:"normalize"`
	BatchSize int      `json:"batch_size"`
	MaxLength *int     `json:"max_length,omitempty"`
}

type EmbedResponse struct {
	Model      string      `json:"model"`
	Dim        int         `json:"dim"`
	Embeddings [][]float32 `json:"embeddings"`
}

// Embed sends a JSON request to the configured embeddings service URL and returns embeddings.
func Embed(ctx context.Context, client *http.Client, embeddingsServiceURL string, embedRequest EmbedRequest) (EmbedResponse, error) {
	serviceURL := strings.TrimSpace(embeddingsServiceURL)
	if serviceURL == "" {
		return EmbedResponse{}, ErrMissingServiceURL
	}

	if len(embedRequest.Texts) == 0 {
		return EmbedResponse{}, ErrMissingTexts
	}

	if _, err := url.ParseRequestURI(serviceURL); err != nil {
		return EmbedResponse{}, fmt.Errorf("invalid embeddings service URL %q: %w", serviceURL, err)
	}

	if client == nil {
		client = &http.Client{Timeout: 30 * time.Second}
	}

	var requestBody bytes.Buffer
	if err := json.NewEncoder(&requestBody).Encode(embedRequest); err != nil {
		return EmbedResponse{}, fmt.Errorf("encode embeddings request: %w", err)
	}

	request, err := http.NewRequestWithContext(ctx, http.MethodPost, serviceURL, &requestBody)
	if err != nil {
		return EmbedResponse{}, fmt.Errorf("build embeddings request: %w", err)
	}
	request.Header.Set("Accept", "application/json")
	request.Header.Set("Content-Type", "application/json")

	response, err := client.Do(request)
	if err != nil {
		return EmbedResponse{}, fmt.Errorf("send embeddings request: %w", err)
	}
	defer response.Body.Close()

	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		responseBody, _ := io.ReadAll(io.LimitReader(response.Body, 4096))
		message := strings.TrimSpace(string(responseBody))
		if message == "" {
			return EmbedResponse{}, fmt.Errorf("embeddings service returned %s", response.Status)
		}

		return EmbedResponse{}, fmt.Errorf("embeddings service returned %s: %s", response.Status, message)
	}

	var embedResponse EmbedResponse
	if err := json.NewDecoder(response.Body).Decode(&embedResponse); err != nil {
		return EmbedResponse{}, fmt.Errorf("decode embeddings response: %w", err)
	}

	return embedResponse, nil
}
