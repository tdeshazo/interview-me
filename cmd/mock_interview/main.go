// mock_interview captures owner-authored answers for the existing Q&A ingester.
package main

import (
	"bufio"
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"math/big"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	_ "github.com/lib/pq"
	"github.com/tdeshazo/interview-me/internal/indexer"
)

func main() {
	if err := run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return
		}
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(args []string, input io.Reader, output, diagnostics io.Writer) error {
	flags := flag.NewFlagSet("mock_interview", flag.ContinueOnError)
	flags.SetOutput(diagnostics)
	session := flags.String("session", "data/interviews/mock.json", "resumable Q&A transcript path")
	question := flags.String("question", "", "interviewer question to record")
	answerFile := flags.String("answer-file", "", "verbatim answer file, or - for stdin; otherwise prompt until a line containing .")
	show := flags.Bool("show", false, "print the transcript as JSON")
	ingest := flags.Bool("import", false, "import the saved transcript into Postgres")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 {
		return errors.New("unexpected positional arguments")
	}
	recording := strings.TrimSpace(*question) != ""
	modes := 0
	for _, enabled := range []bool{recording, *show, *ingest} {
		if enabled {
			modes++
		}
	}
	if modes != 1 || (!recording && *answerFile != "") {
		return errors.New("choose exactly one of -question, -show, or -import; -answer-file requires -question")
	}
	if err := os.MkdirAll(filepath.Dir(*session), 0700); err != nil {
		return fmt.Errorf("create transcript directory: %w", err)
	}
	// Exclusive creation prevents concurrent invocations from losing answers.
	lock, err := os.OpenFile(*session+".lock", os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return fmt.Errorf("lock transcript (if a process crashed, remove its stale .lock file): %w", err)
	}
	defer os.Remove(*session + ".lock")
	if err := lock.Close(); err != nil {
		return fmt.Errorf("close transcript lock: %w", err)
	}
	pairs, err := load(*session)
	if err != nil {
		return err
	}
	if *show {
		return json.NewEncoder(output).Encode(pairs)
	}
	if *ingest {
		return importPairs(pairs, output)
	}
	var answer string
	if *answerFile != "" {
		reader := input
		if *answerFile != "-" {
			file, err := os.Open(*answerFile)
			if err != nil {
				return fmt.Errorf("open answer: %w", err)
			}
			defer file.Close()
			reader = file
		}
		raw, err := io.ReadAll(reader)
		if err != nil {
			return fmt.Errorf("read answer: %w", err)
		}
		answer = string(raw)
	} else {
		fmt.Fprintf(diagnostics, "%s\nEnter your answer; finish with a single . on its own line.\n", *question)
		answer, err = readAnswer(input)
		if err != nil {
			return err
		}
	}
	if strings.TrimSpace(answer) == "" {
		return errors.New("answer is empty; nothing saved")
	}
	id, err := newID(pairs)
	if err != nil {
		return err
	}
	pair := indexer.QuestionAnswerPair{ID: id, Question: *question, Answer: answer}
	pairs = append(pairs, pair)
	if err := save(*session, pairs); err != nil {
		return err
	}
	return json.NewEncoder(output).Encode(pair)
}

func readAnswer(input io.Reader) (string, error) {
	reader := bufio.NewReader(input)
	var answer strings.Builder
	for {
		line, err := reader.ReadString('\n')
		if strings.TrimRight(line, "\r\n") == "." {
			return answer.String(), nil
		}
		answer.WriteString(line)
		if errors.Is(err, io.EOF) {
			return answer.String(), nil
		}
		if err != nil {
			return "", fmt.Errorf("read answer: %w", err)
		}
	}
}

func load(path string) ([]indexer.QuestionAnswerPair, error) {
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return []indexer.QuestionAnswerPair{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read transcript: %w", err)
	}
	var pairs []indexer.QuestionAnswerPair
	if err := json.Unmarshal(raw, &pairs); err != nil {
		return nil, fmt.Errorf("decode transcript: %w", err)
	}
	seen := make(map[int64]bool)
	for i, pair := range pairs {
		if pair.ID >= 0 || seen[pair.ID] || strings.TrimSpace(pair.Question) == "" || strings.TrimSpace(pair.Answer) == "" {
			return nil, fmt.Errorf("invalid transcript entry %d: require unique negative ID and nonempty question and answer", i)
		}
		seen[pair.ID] = true
	}
	return pairs, nil
}

func newID(pairs []indexer.QuestionAnswerPair) (int64, error) {
	seen := make(map[int64]bool, len(pairs))
	for _, pair := range pairs {
		seen[pair.ID] = true
	}
	// Negative random IDs keep interview captures separate from positive corpus IDs.
	for {
		n, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 63))
		if err != nil {
			return 0, fmt.Errorf("generate source ID: %w", err)
		}
		id := -n.Int64()
		if id != 0 && !seen[id] {
			return id, nil
		}
	}
}

func save(path string, pairs []indexer.QuestionAnswerPair) error {
	file, err := os.CreateTemp(filepath.Dir(path), ".interview-*.json")
	if err != nil {
		return fmt.Errorf("create transcript: %w", err)
	}
	defer os.Remove(file.Name())
	defer file.Close()
	encoder := json.NewEncoder(file)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(pairs); err != nil {
		return fmt.Errorf("encode transcript: %w", err)
	}
	if err := file.Sync(); err != nil {
		return fmt.Errorf("sync transcript: %w", err)
	}
	if err := file.Close(); err != nil {
		return fmt.Errorf("close transcript: %w", err)
	}
	if err := os.Rename(file.Name(), path); err != nil {
		return fmt.Errorf("save transcript: %w", err)
	}
	return nil
}

func importPairs(pairs []indexer.QuestionAnswerPair, output io.Writer) error {
	if len(pairs) == 0 {
		return errors.New("transcript is empty; record an answer first")
	}
	databaseURL := strings.TrimSpace(os.Getenv("DATABASE_URL"))
	if databaseURL == "" {
		return errors.New("DATABASE_URL is required for -import")
	}
	db, err := sql.Open("postgres", databaseURL)
	if err != nil {
		return fmt.Errorf("open database: %w", err)
	}
	defer db.Close()
	ingester, err := indexer.New(db)
	if err != nil {
		return err
	}
	signalCtx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	ctx, cancel := context.WithTimeout(signalCtx, 5*time.Minute)
	defer cancel()
	results, err := ingester.IngestQuestionAnswerPairs(ctx, pairs)
	if err != nil {
		return fmt.Errorf("import transcript (local answers retained): %w", err)
	}
	return json.NewEncoder(output).Encode(results)
}
