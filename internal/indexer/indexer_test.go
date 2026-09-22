package indexer

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func TestBuildRetrievalChunks(t *testing.T) {
	t.Parallel()

	answerSentences := make([]string, 18)
	for index := range answerSentences {
		answerSentences[index] = numberedSentence(index + 1)
	}

	answer := strings.Join(answerSentences, " ")
	chunks, err := buildRetrievalChunks(42, "Tell me about a project", answer)
	if err != nil {
		t.Fatalf("buildRetrievalChunks returned error: %v", err)
	}

	if len(chunks) != 3 {
		t.Fatalf("expected 3 chunks, got %d", len(chunks))
	}

	if chunks[0].ChunkKind != "question" {
		t.Fatalf("expected first chunk to be question, got %q", chunks[0].ChunkKind)
	}

	if chunks[1].ChunkKind != "answer" {
		t.Fatalf("expected second chunk to be answer, got %q", chunks[1].ChunkKind)
	}

	if !strings.Contains(chunks[1].SearchText, "Tell me about a project") {
		t.Fatalf("expected answer chunk search text to include question context, got %q", chunks[1].SearchText)
	}

	if !chunks[1].CharStart.Valid || !chunks[1].CharEnd.Valid {
		t.Fatal("expected answer chunk offsets to be set")
	}

	if !chunks[2].CharStart.Valid || chunks[2].CharStart.Int32 <= chunks[1].CharStart.Int32 {
		t.Fatalf("expected later answer chunk to advance start offset, got %d then %d", chunks[1].CharStart.Int32, chunks[2].CharStart.Int32)
	}

	if !strings.Contains(chunks[1].ChunkText, numberedSentence(10)) {
		t.Fatalf("expected first answer chunk to contain sentence overlap boundary, got %q", chunks[1].ChunkText)
	}

	if !strings.HasPrefix(chunks[2].ChunkText, numberedSentence(10)) {
		t.Fatalf("expected second answer chunk to begin with overlapping sentence, got %q", chunks[2].ChunkText)
	}

	var metadata chunkMetadata
	if err := json.Unmarshal(chunks[1].Metadata, &metadata); err != nil {
		t.Fatalf("unmarshal metadata: %v", err)
	}

	if metadata.Strategy != "answer_semantic_chunk_v1" {
		t.Fatalf("expected semantic chunking strategy, got %q", metadata.Strategy)
	}

	if metadata.Model != embeddingModelAllMiniLML6V2 {
		t.Fatalf("expected model %q, got %q", embeddingModelAllMiniLML6V2, metadata.Model)
	}
}

func TestSplitTextIntoSemanticChunksPrefersParagraphs(t *testing.T) {
	t.Parallel()

	firstParagraph := "I build backend services that are reliable and maintainable."
	secondParagraph := "I also work closely with users to improve workflows and data quality."
	answer := firstParagraph + "\n\n" + secondParagraph

	windows := splitTextIntoSemanticChunks(answer, 20, 1)
	if len(windows) != 2 {
		t.Fatalf("expected 2 paragraph chunks, got %d", len(windows))
	}

	if windows[0].Text != firstParagraph {
		t.Fatalf("expected first paragraph chunk %q, got %q", firstParagraph, windows[0].Text)
	}

	if windows[1].Text != secondParagraph {
		t.Fatalf("expected second paragraph chunk %q, got %q", secondParagraph, windows[1].Text)
	}
}

func TestSplitTextIntoSemanticChunksUsesSentenceOverlap(t *testing.T) {
	t.Parallel()

	text := strings.Join([]string{
		"Sentence one explains the project clearly.",
		"Sentence two adds implementation detail.",
		"Sentence three covers tradeoffs carefully.",
		"Sentence four closes with results.",
	}, " ")

	windows := splitTextIntoSemanticChunks(text, 11, 1)
	if len(windows) != 3 {
		t.Fatalf("expected 3 overlapping sentence chunks, got %d", len(windows))
	}

	if windows[0].Text != "Sentence one explains the project clearly. Sentence two adds implementation detail." {
		t.Fatalf("unexpected first chunk %q", windows[0].Text)
	}

	if windows[1].Text != "Sentence two adds implementation detail. Sentence three covers tradeoffs carefully." {
		t.Fatalf("unexpected second chunk %q", windows[1].Text)
	}

	if windows[2].Text != "Sentence three covers tradeoffs carefully. Sentence four closes with results." {
		t.Fatalf("unexpected third chunk %q", windows[2].Text)
	}
}

func numberedSentence(number int) string {
	words := make([]string, 10)
	for index := range words {
		words[index] = fmt.Sprintf("s%dw%d", number, index+1)
	}

	return strings.Join(words, " ") + "."
}
