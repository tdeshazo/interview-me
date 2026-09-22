package indexer

import "testing"

func TestNormalizeHybridSearchRequest(t *testing.T) {
	t.Parallel()

	request := normalizeHybridSearchRequest(HybridSearchRequest{})
	if request.Limit != defaultHybridSearchLimit {
		t.Fatalf("expected default limit %d, got %d", defaultHybridSearchLimit, request.Limit)
	}

	if request.CandidateLimit != defaultHybridSearchCandidateLimit {
		t.Fatalf("expected default candidate limit %d, got %d", defaultHybridSearchCandidateLimit, request.CandidateLimit)
	}
}

func TestNormalizeHybridSearchRequestCapsValues(t *testing.T) {
	t.Parallel()

	request := normalizeHybridSearchRequest(HybridSearchRequest{
		Query:          "  tell me about yourself  ",
		Limit:          500,
		CandidateLimit: 1,
	})

	if request.Query != "tell me about yourself" {
		t.Fatalf("expected trimmed query, got %q", request.Query)
	}

	if request.Limit != maxHybridSearchLimit {
		t.Fatalf("expected capped limit %d, got %d", maxHybridSearchLimit, request.Limit)
	}

	if request.CandidateLimit != request.Limit {
		t.Fatalf("expected candidate limit to be raised to limit %d, got %d", request.Limit, request.CandidateLimit)
	}
}
