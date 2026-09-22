package indexer

import "testing"

func TestVectorLiteral(t *testing.T) {
	t.Parallel()

	got := vectorLiteral([]float32{1, 2.5, -3.25})
	want := "[1,2.5,-3.25]"
	if got != want {
		t.Fatalf("expected %q, got %q", want, got)
	}
}

func TestNormalizeEmbeddingBackfillOptions(t *testing.T) {
	t.Parallel()

	options := normalizeEmbeddingBackfillOptions(EmbeddingBackfillOptions{})
	if options.BatchSize != defaultEmbeddingBatchSize {
		t.Fatalf("expected batch size %d, got %d", defaultEmbeddingBatchSize, options.BatchSize)
	}

	if options.Provider != defaultEmbeddingProvider {
		t.Fatalf("expected provider %q, got %q", defaultEmbeddingProvider, options.Provider)
	}

	if options.DistanceMetric != "cosine" {
		t.Fatalf("expected distance metric cosine, got %q", options.DistanceMetric)
	}
}
