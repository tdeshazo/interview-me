#!/usr/bin/env bash

set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
DATA_FILE="${1:-$ROOT_DIR/data/questions_answers.json}"
DATABASE_URL="${DATABASE_URL:-}"

if [[ -z "$DATABASE_URL" ]]; then
  echo "DATABASE_URL is required" >&2
  exit 1
fi

if [[ ! -f "$DATA_FILE" ]]; then
  echo "data file not found: $DATA_FILE" >&2
  exit 1
fi

if ! command -v psql >/dev/null 2>&1; then
  echo "psql is required" >&2
  exit 1
fi

if [[ -z "$(psql "$DATABASE_URL" -Atqc "select to_regclass('public.interview_conversations')")" ]]; then
  psql "$DATABASE_URL" -v ON_ERROR_STOP=1 -f "$ROOT_DIR/sql/schema/001_extensions.sql"
  psql "$DATABASE_URL" -v ON_ERROR_STOP=1 -f "$ROOT_DIR/sql/schema/002_interview_rag.sql"
fi

(
  cd "$ROOT_DIR"
  GOCACHE="${GOCACHE:-/tmp/go-build}" go run ./cmd/import_question_answers \
    -database-url "$DATABASE_URL" \
    -file "$DATA_FILE"
)

psql "$DATABASE_URL" -c "SELECT count(*) AS interview_conversations FROM interview_conversations;"
psql "$DATABASE_URL" -c "SELECT count(*) AS retrieval_chunks FROM retrieval_chunks;"
