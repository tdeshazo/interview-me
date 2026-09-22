---
name: interview-me
description: Project context for the Interview Me application. Use this file to understand the product goal, system boundaries, retrieval architecture, and implementation priorities before making code changes.
---

# Interview Me

## Purpose

Build an interview application that stores a large library of interview questions and authored answers, then retrieves the best matching material to power a website experience.

The system should let the site ask, search, and summarize against grounded personal interview content instead of generating unsupported answers.

## Product Definition

- The core content is a curated set of interview questions with user-authored answers.
- The application will eventually be embedded into the user's website.
- Retrieval quality matters more than broad generative behavior.
- Responses should stay anchored to stored questions, answers, and answer chunks.

## Technical Direction

- Backend language: Go
- Retrieval store: Postgres with ParadeDB for full-text and hybrid retrieval
- Vector storage: keep vectors in the same database used for retrieval
- NLP sidecar: Python gRPC service for tokenization and related embedding/text-processing work
- Contract boundary: `embeddings.proto`

## System Responsibilities

### Go Service

- Owns ingestion, orchestration, retrieval, ranking, and HTTP APIs
- Calls the Python gRPC service for text processing
- Writes canonical content, chunks, metadata, and vectors into Postgres
- Exposes endpoints that the website can consume directly

### Python gRPC Service

- Owns tokenizer/model-facing text processing
- Keeps ML and NLP concerns out of the Go application
- Must remain a narrow, well-defined dependency behind gRPC

### Postgres + ParadeDB

- Acts as the source of truth for stored interview content
- Supports BM25/full-text retrieval over questions and answers
- Supports vector similarity for semantic recall
- Supports hybrid ranking that combines lexical and semantic relevance

## Retrieval Model

Index the content at multiple levels:

- interview question
- full authored answer
- answer chunks for fine-grained retrieval
- metadata such as topic, company, role, seniority, and source identifiers

Hybrid retrieval should be the default:

- use lexical search to catch exact phrasing and named entities
- use semantic search to catch paraphrases and concept matches
- fuse results into a single ranked list

Returned results should preserve provenance:

- question id
- answer id
- chunk id when applicable
- rank signals or scores

## Ingestion Expectations

- Ingestion must be idempotent
- Raw authored content should be preserved
- Chunking rules should be deterministic
- Embeddings/tokenization should be reproducible for the same input
- Schema and indexing decisions should favor reindexing without data loss

## API Expectations

The eventual website integration should be able to:

- search interview questions and answers
- retrieve the best supporting answer snippets for a prompt
- render grounded responses with source references
- support future UI filters such as topic, role, or company

## Repository Direction

Current repository shape suggests these ownership boundaries:

- `internal/httpserver`: HTTP routes and server concerns
- `internal/service`: application use cases
- `internal/indexer`: ingestion and indexing workflows
- `internal/config`: runtime configuration
- `sql/queries`: retrieval SQL, including hybrid search
- `embeddings.proto`: gRPC contract shared with the Python service

## Engineering Guardrails

- Keep business logic in Go, not in SQL migrations or handlers
- Keep Python focused on NLP execution, not product orchestration
- Prefer explicit SQL and typed interfaces over magic abstractions
- Design retrieval so it can be tested offline with fixed fixtures
- Favor grounded answers over speculative generation
- Treat ranking behavior as a product surface that should be observable and tunable

## Near-Term Priorities

1. Define the Postgres schema for questions, answers, chunks, embeddings, and metadata.
2. Implement the Go ingestion pipeline that chunks content and calls the gRPC service.
3. Implement ParadeDB-backed hybrid retrieval SQL and wire it into the Go service.
4. Expose HTTP endpoints for search and retrieval that the website can embed.
5. Add tests for chunking, ranking, and retrieval correctness.

## Non-Goals For Now

- General-purpose chat without retrieval
- Answer synthesis that is not tied back to stored interview content
- Premature UI complexity before retrieval quality is solid
