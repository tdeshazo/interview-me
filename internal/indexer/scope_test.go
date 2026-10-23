package indexer

import "testing"

func TestClearlyOutOfScopeRequests(t *testing.T) {
	t.Parallel()
	tests := []struct {
		query string
		want  bool
	}{
		{query: "How do I build a web application gateway?", want: true},
		{query: "Can you write a SQL query for me?", want: true},
		{query: "How did you build the gateway?", want: false},
		{query: "How do I describe your gateway work?", want: false},
		{query: "What did you learn from the GPT-2 project?", want: false},
	}
	for _, test := range tests {
		if got := isClearlyOutOfScope(test.query); got != test.want {
			t.Errorf("isClearlyOutOfScope(%q) = %t, want %t", test.query, got, test.want)
		}
	}
}

func TestClassifySearchStatusInspectsSemanticCandidates(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		model string
		items []HybridSearchItem
		want  SearchStatus
	}{
		{
			name:  "distant results",
			model: embeddingModelAllMiniLML6V2,
			items: []HybridSearchItem{{SemanticRank: 1, SemanticDistance: 0.88}},
			want:  SearchStatusNoRelevantMaterial,
		},
		{
			name:  "nearest semantic hit is not first hybrid hit",
			model: embeddingModelAllMiniLML6V2,
			items: []HybridSearchItem{
				{LexicalRank: 1, SemanticDistance: 2},
				{SemanticRank: 1, SemanticDistance: 0.68},
			},
			want: SearchStatusNeedsEvidence,
		},
		{
			name:  "no semantic evidence",
			model: embeddingModelAllMiniLML6V2,
			items: []HybridSearchItem{{LexicalRank: 1, SemanticDistance: 2}},
			want:  SearchStatusNoRelevantMaterial,
		},
		{
			name:  "different model is not calibrated",
			model: "different-model",
			items: []HybridSearchItem{{SemanticRank: 1, SemanticDistance: 0.88}},
			want:  SearchStatusUncalibrated,
		},
	}
	for _, test := range tests {
		if got := classifySearchStatus(test.model, test.items); got != test.want {
			t.Errorf("%s: classifySearchStatus() = %q, want %q", test.name, got, test.want)
		}
	}
}
