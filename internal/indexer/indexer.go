package indexer

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/tdeshazo/interview-me/internal/database"
)

const (
	embeddingModelAllMiniLML6V2         = "sentence-transformers/all-MiniLM-L6-v2"
	defaultSemanticChunkMaxWords        = 100
	defaultSemanticChunkOverlapSentence = 1
	defaultFallbackWordChunkOverlap     = 0
)

var (
	ErrEmptyQuestionAnswerPairs = errors.New("question-answer pairs required")
	ErrMissingDatabase          = errors.New("missing database")
)

type Ingester struct {
	db *sql.DB
}

type QuestionAnswerPair struct {
	ID       int64  `json:"id"`
	Question string `json:"question"`
	Answer   string `json:"answer"`
}

type IngestResult struct {
	ConversationID int64 `json:"conversation_id"`
	SourceItemID   int64 `json:"source_item_id"`
	ChunkCount     int   `json:"chunk_count"`
}

type chunkMetadata struct {
	SourceTurnIndex  int    `json:"source_turn_index"`
	Strategy         string `json:"strategy"`
	Model            string `json:"model,omitempty"`
	MaxWords         int    `json:"max_words,omitempty"`
	OverlapSentences int    `json:"overlap_sentences,omitempty"`
	SplitUnit        string `json:"split_unit,omitempty"`
}

type textWindow struct {
	Text       string
	StartRune  int32
	EndRune    int32
	TokenCount int32
}

type wordSpan struct {
	startByte int
	endByte   int
}

type textSpan struct {
	startByte int
	endByte   int
	wordCount int
}

func New(db *sql.DB) (*Ingester, error) {
	if db == nil {
		return nil, ErrMissingDatabase
	}

	return &Ingester{db: db}, nil
}

func (ingester *Ingester) IngestQuestionAnswerPairs(ctx context.Context, pairs []QuestionAnswerPair) ([]IngestResult, error) {
	if len(pairs) == 0 {
		return nil, ErrEmptyQuestionAnswerPairs
	}

	tx, err := ingester.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin ingestion transaction: %w", err)
	}
	defer tx.Rollback()

	queries := database.New(tx)
	results := make([]IngestResult, 0, len(pairs))

	for pairIndex, pair := range pairs {
		if err := validatePair(pair); err != nil {
			return nil, fmt.Errorf("pair %d: %w", pairIndex, err)
		}
		question := strings.TrimSpace(pair.Question)
		answer := strings.TrimSpace(pair.Answer)

		existing, err := queries.GetQuestionAnswerPairForImport(ctx, pair.ID)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return nil, fmt.Errorf("load conversation for source item %d: %w", pair.ID, err)
		}
		if err == nil && existing.Question == question && existing.Answer == answer && existing.ChunkCount > 0 {
			results = append(results, IngestResult{
				ConversationID: existing.ID,
				SourceItemID:   pair.ID,
				ChunkCount:     int(existing.ChunkCount),
			})
			continue
		}

		conversation, err := queries.UpsertQuestionAnswerPair(ctx, database.UpsertQuestionAnswerPairParams{
			SourceItemID: pair.ID,
			Question:     question,
			Answer:       answer,
		})
		if err != nil {
			return nil, fmt.Errorf("upsert conversation for source item %d: %w", pair.ID, err)
		}

		if err := queries.DeleteRetrievalChunksForConversation(ctx, conversation.ID); err != nil {
			return nil, fmt.Errorf("delete chunks for conversation %d: %w", conversation.ID, err)
		}

		chunks, err := buildRetrievalChunks(conversation.ID, conversation.Question, conversation.Answer)
		if err != nil {
			return nil, fmt.Errorf("build chunks for source item %d: %w", pair.ID, err)
		}

		for _, chunk := range chunks {
			if _, err := queries.UpsertRetrievalChunk(ctx, chunk); err != nil {
				return nil, fmt.Errorf("upsert chunk %d for conversation %d: %w", chunk.ChunkIndex, conversation.ID, err)
			}
		}

		results = append(results, IngestResult{
			ConversationID: conversation.ID,
			SourceItemID:   conversation.SourceItemID,
			ChunkCount:     len(chunks),
		})
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit ingestion transaction: %w", err)
	}

	return results, nil
}

func validatePair(pair QuestionAnswerPair) error {
	if strings.TrimSpace(pair.Question) == "" {
		return errors.New("question is required")
	}

	if strings.TrimSpace(pair.Answer) == "" {
		return errors.New("answer is required")
	}

	return nil
}

func buildRetrievalChunks(conversationID int64, question string, answer string) ([]database.UpsertRetrievalChunkParams, error) {
	question = strings.TrimSpace(question)
	answer = strings.TrimSpace(answer)

	questionMetadata, err := marshalChunkMetadata(chunkMetadata{
		SourceTurnIndex: 0,
		Strategy:        "question_v1",
	})
	if err != nil {
		return nil, err
	}

	questionTokenCount := int32(len(strings.Fields(question)))
	chunks := []database.UpsertRetrievalChunkParams{
		{
			ConversationID: conversationID,
			ChunkIndex:     0,
			ChunkKind:      "question",
			SpeakerRole:    "user",
			QuestionText:   question,
			AnswerText:     answer,
			ChunkText:      question,
			SearchText:     question,
			TokenCount:     sql.NullInt32{Int32: questionTokenCount, Valid: questionTokenCount > 0},
			Metadata:       questionMetadata,
		},
	}

	answerWindows := splitTextIntoSemanticChunks(answer, defaultSemanticChunkMaxWords, defaultSemanticChunkOverlapSentence)
	for _, window := range answerWindows {
		metadata, err := marshalChunkMetadata(chunkMetadata{
			SourceTurnIndex:  1,
			Strategy:         "answer_semantic_chunk_v1",
			Model:            embeddingModelAllMiniLML6V2,
			MaxWords:         defaultSemanticChunkMaxWords,
			OverlapSentences: defaultSemanticChunkOverlapSentence,
			SplitUnit:        "paragraph_sentence",
		})
		if err != nil {
			return nil, err
		}

		chunks = append(chunks, database.UpsertRetrievalChunkParams{
			ConversationID: conversationID,
			ChunkIndex:     int32(len(chunks)),
			ChunkKind:      "answer",
			SpeakerRole:    "assistant",
			QuestionText:   question,
			AnswerText:     answer,
			ChunkText:      window.Text,
			SearchText:     composeSearchText(question, window.Text),
			TokenCount:     sql.NullInt32{Int32: window.TokenCount, Valid: window.TokenCount > 0},
			CharStart:      sql.NullInt32{Int32: window.StartRune, Valid: true},
			CharEnd:        sql.NullInt32{Int32: window.EndRune, Valid: true},
			Metadata:       metadata,
		})
	}

	return chunks, nil
}

func composeSearchText(question string, answerChunk string) string {
	return strings.TrimSpace("question: " + strings.TrimSpace(question) + "\nanswer: " + strings.TrimSpace(answerChunk))
}

func marshalChunkMetadata(metadata chunkMetadata) (json.RawMessage, error) {
	raw, err := json.Marshal(metadata)
	if err != nil {
		return nil, fmt.Errorf("marshal chunk metadata: %w", err)
	}

	return raw, nil
}

func splitTextIntoSemanticChunks(text string, maxWords int, overlapSentences int) []textWindow {
	paragraphs := collectParagraphSpans(text)
	if len(paragraphs) == 0 {
		return nil
	}

	if maxWords <= 0 {
		maxWords = defaultSemanticChunkMaxWords
	}

	if overlapSentences < 0 {
		overlapSentences = defaultSemanticChunkOverlapSentence
	}

	windows := make([]textWindow, 0, len(paragraphs))
	for _, paragraph := range paragraphs {
		if paragraph.wordCount == 0 {
			continue
		}

		if paragraph.wordCount <= maxWords {
			windows = append(windows, buildTextWindowFromSpan(text, paragraph))
			continue
		}

		windows = append(windows, splitParagraphIntoSentenceChunks(text, paragraph, maxWords, overlapSentences)...)
	}

	return windows
}

func collectParagraphSpans(text string) []textSpan {
	var spans []textSpan

	startByte := -1
	lastContentEnd := 0
	lineStart := 0
	for lineStart <= len(text) {
		lineEnd := lineStart
		for lineEnd < len(text) && text[lineEnd] != '\n' {
			lineEnd++
		}

		line := text[lineStart:lineEnd]
		if strings.TrimSpace(line) == "" {
			if startByte >= 0 {
				span := newTrimmedSpan(text, startByte, lastContentEnd)
				if span.wordCount > 0 {
					spans = append(spans, span)
				}
				startByte = -1
			}
		} else {
			if startByte < 0 {
				startByte = lineStart
			}
			lastContentEnd = lineEnd
		}

		if lineEnd == len(text) {
			break
		}
		lineStart = lineEnd + 1
	}

	if startByte >= 0 {
		span := newTrimmedSpan(text, startByte, lastContentEnd)
		if span.wordCount > 0 {
			spans = append(spans, span)
		}
	}

	return spans
}

func splitParagraphIntoSentenceChunks(text string, paragraph textSpan, maxWords int, overlapSentences int) []textWindow {
	sentences := collectSentenceSpans(text[paragraph.startByte:paragraph.endByte], paragraph.startByte)
	if len(sentences) == 0 {
		return splitSpanIntoWordWindows(text, paragraph, maxWords)
	}

	windows := make([]textWindow, 0, len(sentences))
	for startSentence := 0; startSentence < len(sentences); {
		if sentences[startSentence].wordCount > maxWords {
			windows = append(windows, splitSpanIntoWordWindows(text, sentences[startSentence], maxWords)...)
			startSentence++
			continue
		}

		endSentence := startSentence
		windowWords := 0
		for endSentence < len(sentences) {
			if sentences[endSentence].wordCount > maxWords {
				break
			}

			nextWords := windowWords + sentences[endSentence].wordCount
			if endSentence > startSentence && nextWords > maxWords {
				break
			}

			windowWords = nextWords
			endSentence++
		}

		if endSentence == startSentence {
			windows = append(windows, splitSpanIntoWordWindows(text, sentences[startSentence], maxWords)...)
			startSentence++
			continue
		}

		windows = append(windows, buildTextWindowFromSpan(text, textSpan{
			startByte: sentences[startSentence].startByte,
			endByte:   sentences[endSentence-1].endByte,
			wordCount: windowWords,
		}))

		if endSentence == len(sentences) {
			break
		}

		if overlapSentences <= 0 {
			startSentence = endSentence
			continue
		}

		nextStart := endSentence - overlapSentences
		if nextStart <= startSentence {
			nextStart = endSentence
		}
		startSentence = nextStart
	}

	return windows
}

func collectSentenceSpans(text string, baseOffset int) []textSpan {
	var spans []textSpan

	startByte := -1
	for byteIndex := 0; byteIndex < len(text); {
		runeValue, runeSize := utf8.DecodeRuneInString(text[byteIndex:])
		if startByte < 0 {
			if unicode.IsSpace(runeValue) {
				byteIndex += runeSize
				continue
			}
			startByte = byteIndex
		}

		if isSentenceBoundaryRune(runeValue) {
			endByte := byteIndex + runeSize
			for nextByte := endByte; nextByte < len(text); {
				nextRune, nextSize := utf8.DecodeRuneInString(text[nextByte:])
				if isSentenceCloserRune(nextRune) {
					endByte = nextByte + nextSize
					nextByte += nextSize
					continue
				}
				break
			}

			span := newTrimmedSpan(text, startByte, endByte)
			if span.wordCount > 0 {
				span.startByte += baseOffset
				span.endByte += baseOffset
				spans = append(spans, span)
			}
			startByte = -1
		}

		byteIndex += runeSize
	}

	if startByte >= 0 {
		span := newTrimmedSpan(text, startByte, len(text))
		if span.wordCount > 0 {
			span.startByte += baseOffset
			span.endByte += baseOffset
			spans = append(spans, span)
		}
	}

	return spans
}

func splitSpanIntoWordWindows(text string, span textSpan, maxWords int) []textWindow {
	windows := splitTextIntoWordWindows(text[span.startByte:span.endByte], maxWords, defaultFallbackWordChunkOverlap)
	if len(windows) == 0 {
		return []textWindow{buildTextWindowFromSpan(text, span)}
	}

	runeOffset := int32(utf8.RuneCountInString(text[:span.startByte]))
	for index := range windows {
		windows[index].StartRune += runeOffset
		windows[index].EndRune += runeOffset
	}

	return windows
}

func buildTextWindowFromSpan(text string, span textSpan) textWindow {
	chunkText := strings.TrimSpace(text[span.startByte:span.endByte])
	return textWindow{
		Text:       chunkText,
		StartRune:  int32(utf8.RuneCountInString(text[:span.startByte])),
		EndRune:    int32(utf8.RuneCountInString(text[:span.endByte])),
		TokenCount: int32(span.wordCount),
	}
}

func newTrimmedSpan(text string, startByte int, endByte int) textSpan {
	for startByte < endByte {
		runeValue, runeSize := utf8.DecodeRuneInString(text[startByte:endByte])
		if !unicode.IsSpace(runeValue) {
			break
		}
		startByte += runeSize
	}

	for startByte < endByte {
		runeValue, runeSize := utf8.DecodeLastRuneInString(text[startByte:endByte])
		if !unicode.IsSpace(runeValue) {
			break
		}
		endByte -= runeSize
	}

	return textSpan{
		startByte: startByte,
		endByte:   endByte,
		wordCount: len(collectWordSpans(text[startByte:endByte])),
	}
}

func isSentenceBoundaryRune(r rune) bool {
	return r == '.' || r == '!' || r == '?'
}

func isSentenceCloserRune(r rune) bool {
	switch r {
	case '"', '\'', ')', ']', '}', '”', '’':
		return true
	default:
		return false
	}
}

func splitTextIntoWordWindows(text string, chunkSizeWords int, chunkOverlapWords int) []textWindow {
	wordSpans := collectWordSpans(text)
	if len(wordSpans) == 0 {
		return nil
	}

	if chunkSizeWords <= 0 {
		chunkSizeWords = defaultSemanticChunkMaxWords
	}

	if chunkOverlapWords < 0 || chunkOverlapWords >= chunkSizeWords {
		chunkOverlapWords = defaultFallbackWordChunkOverlap
	}

	windows := make([]textWindow, 0, 1+(len(wordSpans)/chunkSizeWords))
	for startWord := 0; startWord < len(wordSpans); {
		endWord := startWord + chunkSizeWords
		if endWord > len(wordSpans) {
			endWord = len(wordSpans)
		}

		startByte := wordSpans[startWord].startByte
		endByte := wordSpans[endWord-1].endByte

		windows = append(windows, textWindow{
			Text:       strings.TrimSpace(text[startByte:endByte]),
			StartRune:  int32(utf8.RuneCountInString(text[:startByte])),
			EndRune:    int32(utf8.RuneCountInString(text[:endByte])),
			TokenCount: int32(endWord - startWord),
		})

		if endWord == len(wordSpans) {
			break
		}

		nextStart := endWord - chunkOverlapWords
		if nextStart <= startWord {
			nextStart = endWord
		}
		startWord = nextStart
	}

	return windows
}

func collectWordSpans(text string) []wordSpan {
	var spans []wordSpan

	inWord := false
	startByte := 0
	for byteIndex, runeValue := range text {
		if unicode.IsSpace(runeValue) {
			if inWord {
				spans = append(spans, wordSpan{startByte: startByte, endByte: byteIndex})
				inWord = false
			}
			continue
		}

		if !inWord {
			startByte = byteIndex
			inWord = true
		}
	}

	if inWord {
		spans = append(spans, wordSpan{startByte: startByte, endByte: len(text)})
	}

	return spans
}
