# Implementation improvement roadmap

Updated September 22, 2026. Goal: answer questions about the owner's experience, views, and work. Current priority: improve the existing Go/ParadeDB implementation and evaluate Jev as an optional decision layer.

## Recommendation

Retain Go orchestration, PostgreSQL/ParadeDB, sqlc, and the embeddings sidecar. Improve indexing correctness, candidate selection, and retrieval evaluation before building a broader owner application. Trial Jev after retrieval, where it can assess which passages support an answer. Add an interaction layer once evidence selection is measurable.

See [Jev integration assessment](docs/jev-assessment.md) for verified capabilities, integration design, failure behavior, and experiment criteria. No application changes or live Jev inference were performed for this assessment.

## Existing strengths and verified gaps

The repository implements transactional Q&A ingestion, deterministic paragraph/sentence chunking, model-aware embedding storage, hybrid search with reciprocal rank fusion, and an HTTP API with basic authentication. The uncached Go test suite passed during the initial assessment; those tests do not establish live SQL correctness or retrieval quality.

The local ignored corpus contains 53 answered questions with unique IDs and no empty answers. Record 6 has repeated paragraphs. A fresh checkout needs synthetic fixtures; personal content remains a separate input. No live database, production deployment, or external embedding service was assessed.

| Priority | Finding | Proposed improvement |
| --- | --- | --- |
| P0 | Ingestion deletes every chunk for an imported conversation, cascading deletion of its embeddings, even for unchanged content. | Skip unchanged input; track content/chunking revisions; schedule embeddings for changed chunks; expose readiness. |
| P0 | Backfill marks a model active before processing all chunks; search selects the newest active model. | Separate building from serving, verify coverage, and switch the serving model atomically. |
| P0 | Backfill checks batch dimensions/count but not model identity. Search checks declared dimensions without validating actual vector length or finite values. | Validate identity, count, actual lengths, and finite numbers at the embedding adapter boundary. |
| P0 | Model metadata permits multiple distance metrics, while search always uses cosine distance. | Explicitly support cosine only initially, rejecting incompatible configuration; add other metrics with matching query/index tests. |
| P1 | SQL selects one best chunk per conversation per branch, one display snippet, and then the final limit. | Separate internal candidate retrieval from final presentation; retain enough answer passages for reranking. |
| P1 | Snippet selection favors a lexical answer hit over a semantic hit. If question chunks win, it can select the first answer chunk regardless of that passage's relevance. | Preserve hit provenance and distinguish discovery matches from selected answer evidence. |
| P1 | Search fails when embeddings fail, although lexical retrieval could remain useful. | Add an explicitly reported lexical-only fallback and bounded deadlines. |
| P1 | The stored token count is a word count; chunk metadata names a fixed model although chunking is paragraph/sentence based. | Record chunking strategy and embedding revision separately; obtain tokenizer counts from the sidecar when enforcing limits. |
| Before public exposure | Anonymous search returns full answers without visibility predicates. | Protect raw search or restrict it to explicitly public records; enforce eligibility before external scoring. |

Evidence: `internal/indexer/indexer.go`, `embedding_backfill.go`, `hybrid_search.go`, `internal/embeddings`, `internal/httpserver/routes.go`, and `sql/queries`. Hybrid-search tests currently cover request normalization; backfill tests cover option normalization and vector serialization. Performance/relevance benefits remain hypotheses until measured.

## Ordered delivery slices

Each slice should be reviewable and useful independently. Acceptance gates replace the previous broad calendar-led product plan.

### 1. Establish the retrieval baseline

Scope: synthetic fixtures, database integration tests, a small evaluation command, and reproducible setup instructions.

- Record the actual PostgreSQL, pg_search, pgvector, and embedding model versions.
- Start with 40–60 labeled queries covering paraphrases, exact terms, near misses, late-answer evidence, multi-source questions, and unknowns. Keep a held-out subset.
- Compare lexical-only, semantic-only, and current hybrid rankings with identical budgets.
- Report candidate recall, evidence recall@5, nDCG@5, duplicate-source rate, and p50/p95 latency. Save source IDs and ranking signals.
- Use synthetic or explicitly approved material for external experiments. Version corpus, judgments, chunking configuration, and models.

Gate: one reproducible command produces a baseline report; a fresh database executes the real search SQL; fixtures verify evidence near the end of long answers.

### 2. Repair ingestion and embedding lifecycle

Scope: indexer, embedding adapters, schema/queries, and backfill CLI. Regenerate sqlc output from source queries.

- Make identical imports a no-op for chunks and embeddings. Hash canonical content together with the chunking version; validate source identifiers against the import contract.
- Mark changed content pending until its matching embeddings are ready. Preserve the last published revision while preparing a replacement when serving public content.
- Use durable pending-work records or equivalent database state for retries. Start with the existing backfill command as the worker.
- Pin an embedding revision, validate every batch, prevent mixed models, and activate after coverage verification. Serialize concurrent changes or verify revisions at activation.
- Treat model, normalization, or truncation changes as a new embedding revision even when dimensions match.

Gate: unchanged reimport preserves IDs/vectors; interrupted backfill resumes; malformed vectors and model changes are rejected; concurrent ingestion cannot activate stale coverage.

### 3. Improve candidate retrieval and evidence selection

Scope: `sql/queries/hybrid_search.sql`, `internal/indexer/hybrid_search.go`, and a small application service if orchestration outgrows the indexer.

- Preserve public request limits and response compatibility while introducing an internal shortlist size distinct from the final result count.
- Begin with 20–40 candidate passages and a measured per-conversation cap. Preserve lexical and semantic hits with deterministic tie-breaking.
- Retrieve question context plus answer passages; avoid repeating full answers in every candidate. Expand selected passages to adjacent context when needed within a token budget.
- Distinguish matched question/chunk IDs from displayed evidence IDs and offsets. Preserve the meaning of existing ranking fields.
- Add lexical fallback and explicit retrieval deadlines.
- Inspect `EXPLAIN (ANALYZE, BUFFERS)` in a controlled database before adding indexes or restructuring for speed. An ANN index is not automatically useful for the current windowed query shape.

Gate: candidate recall does not regress; snippet regressions have fixtures; lexical search works during an embedding outage; plans and latency are captured for the deployed extension versions.

ParadeDB's current guidance supports rank fusion and checking execution plans. Verify version compatibility before adopting new syntax. The [official documentation export](https://docs.paradedb.com/llms-full.txt) was fetched successfully after the initial browser fetch failed.

### 4. Evaluate Jev behind an optional integration

Scope: a narrow HTTP adapter such as `internal/decisions/typesafe.go`, evaluation fixtures, and a consumer-owned evidence-assessment interface.

- Compare corrected hybrid search with and without Jev using identical shortlists.
- Assess direct support separately from topical relevance; preserve evidence that contradicts the query's premise.
- Start in evaluation or shadow mode: record proposed rankings without changing results.
- Pin model and rubric versions. Bound concurrency, total scoring time, retries, and request budgets.
- On scoring failure preserve the complete baseline ordering and report degraded mode. Provider errors are not negative evidence judgments.

Gate: held-out evaluation demonstrates useful ranking improvement without unacceptable recall, latency, or availability loss. Detailed trial criteria are in the Jev assessment.

### 5. Expose evidence-aware interaction

Scope: a small conversation service and endpoint over improved retrieval, plus minimal website integration.

- First support authored excerpts with source references; add synthesis through a separate generation adapter when required.
- Jev can select a response mode; authored content or a generator supplies the words.
- Represent supported answers, partial evidence, clarification, conflicting evidence, and insufficient evidence explicitly.
- Bound session context and distinguish owner sources from visitor assertions. Feedback never automatically updates the corpus.
- Keep an approved style profile small and versioned. Use unanswered questions to guide future interviews.

Gate: realistic follow-ups resolve correctly, references support displayed claims, and missing/conflicting evidence produces appropriate responses. If generation streams, update the logging wrapper to support flushing and test the HTTP path.

## Delivery decision

Prioritize slices 1–3 now. Build the offline Jev adapter/evaluation alongside slice 3 using fixed shortlists. Interaction routing follows after the ranking trial demonstrates value.

Jev cannot fix stale embeddings, restore candidates discarded by SQL, supply missing personal facts, or enforce publication rights. Keep the implementation useful with Jev disabled.

Defer a large owner dashboard, database replacement, fine-tuning, voice, and avatars until retrieval and answer support are demonstrably better.
