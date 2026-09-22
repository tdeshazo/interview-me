package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	_ "github.com/lib/pq"

	"github.com/tdeshazo/interview-me/internal/indexer"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() error {
	var (
		databaseURL = flag.String("database-url", strings.TrimSpace(os.Getenv("DATABASE_URL")), "Postgres connection string")
		dataFile    = flag.String("file", "data/questions_answers.json", "path to question/answer JSON file")
	)
	flag.Parse()

	if strings.TrimSpace(*databaseURL) == "" {
		return fmt.Errorf("database-url is required")
	}

	file, err := os.Open(*dataFile)
	if err != nil {
		return fmt.Errorf("open input file: %w", err)
	}
	defer file.Close()

	var pairs []indexer.QuestionAnswerPair
	if err := json.NewDecoder(file).Decode(&pairs); err != nil {
		return fmt.Errorf("decode input file: %w", err)
	}

	db, err := sql.Open("postgres", *databaseURL)
	if err != nil {
		return fmt.Errorf("open database: %w", err)
	}
	defer db.Close()

	pingCtx, cancelPing := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancelPing()
	if err := db.PingContext(pingCtx); err != nil {
		return fmt.Errorf("ping database: %w", err)
	}

	ingester, err := indexer.New(db)
	if err != nil {
		return fmt.Errorf("create ingester: %w", err)
	}

	ingestCtx, cancelIngest := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancelIngest()

	results, err := ingester.IngestQuestionAnswerPairs(ingestCtx, pairs)
	if err != nil {
		return err
	}

	totalChunks := 0
	for _, result := range results {
		totalChunks += result.ChunkCount
	}

	fmt.Printf("pairs=%d chunks=%d\n", len(results), totalChunks)
	return nil
}
