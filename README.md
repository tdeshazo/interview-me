# Interview Me

Go and ParadeDB storage and retrieval for questions about the owner's experience, views, and work.

## Public-site facts

[`fixtures/site_facts.json`](fixtures/site_facts.json) contains 33 source-linked Q&A records drawn from [Travis’s site](https://travis.deshazo.dev/) and its [linked résumé](https://travis.deshazo.dev/files/Travis_DeShazo_Resume.pdf). They are written in third person to distinguish published claims from answers recorded during an interview. IDs in the reserved negative `-200000001` range are stable across imports.

The linked résumé predates Travis’s April 2026 departure from ExxonMobil and still lists that role as current. For current employment dates, the facts use the website, which lists Senior Solutions Architect at Addison Group from April 2026. The résumé supplies further historical metrics and project details. Each answer includes its source URL.

With the repository’s ParadeDB running, the schema installed in the database named by `DATABASE_URL`, and that variable set, import with:

```sh
go run ./cmd/mock_interview -session fixtures/site_facts.json -import
```

This uses the same transactional importer as interview transcripts. It preserves chunks for unchanged facts and rebuilds chunks for edited facts; backfill embeddings after changes.

## Mock interview harness

Run from the repository root. Capture requires only Go; it does not need a running database or model service.

```sh
go run ./cmd/mock_interview -question "Tell me about a project you are proud of. What was your role, and what changed because of your work?"
```

Enter a multiline answer, ending with a single `.` on its own line (EOF also finishes an answer). Each invocation appends one Q&A pair to `data/interviews/mock.json`. Use `-session data/interviews/another.json` for a separate interview. The default location is ignored by Git; transcript files are created with owner-only permissions.

For an interview in chat, the assistant asks one question at a time, follows up for concrete examples, and records each user answer using an answer file. At the owner's request, remove pauses and filler words and correct grammar while preserving the meaning. Keep feedback and suggested answers outside the transcript. Do not invent personal facts or import sample answers as the owner's history.

```sh
go run ./cmd/mock_interview -question "What tradeoff did you make?" -answer-file /tmp/interview-answer.txt
go run ./cmd/mock_interview -show
```

`-answer-file -` reads an answer from stdin, preserving its line breaks and allowing literal dot lines. Save answer files directly rather than interpolating their contents into shell commands. Capture prints the saved pair as JSON; prompts and errors go to stderr. Empty answers and malformed transcripts are rejected without replacing prior answers. Concurrent use of the same transcript is rejected with a lock error; after a crashed process, remove its `.lock` file only once that process is no longer running.

Suggested interview sequence:

1. Background: What work do you do, and how did you get here?
2. Impact: Describe a project, your specific contribution, and its outcome.
3. Judgment: What alternatives did you consider, and why did you choose this approach?
4. Collaboration: Describe a disagreement and how you handled it.
5. Learning: What failed, what did you learn, and what would you do differently?
6. Direction: What work would you like to do next, and why?

Follow-ups are separate Q&A pairs. Make each question self-contained by naming the project or situation so it is useful when retrieved independently.

### Populate the database

With the schema already installed and `DATABASE_URL` exported:

```sh
go run ./cmd/mock_interview -import
```

For a fresh ParadeDB database, the existing bootstrap/import script installs schemas 001 and 002 before importing:

```sh
bash scripts/import_question_answers.sh data/interviews/mock.json
```

Import writes conversations, turns, and retrieval chunks in one transaction. Failed imports retain the local transcript for retry. Captures use random negative source IDs to avoid the existing positive corpus IDs; preserve these IDs when moving or editing transcripts. Negative source IDs are reserved for this harness by convention. Transcript JSON uses the existing importer's array format.

Reimport leaves unchanged records and their embeddings intact. An edited answer rebuilds that record's chunks and removes their previous embeddings, so run the backfill after each import that adds or changes answers. Embedding generation remains a separate step; see `go run ./cmd/backfill_embeddings -help` for model service options. Capture/import alone does not make new answers semantically searchable.

### Enable semantic retrieval

The search API combines ParadeDB lexical matches with vectors from a local gRPC embedding service. Build and run the [Python embedding server](https://github.com/tdeshazo/python-embedding-server) using its `Dockerfile.grpc` (which downloads the default `sentence-transformers/all-MiniLM-L6-v2` model during the build):

```sh
git clone https://github.com/tdeshazo/python-embedding-server.git /tmp/python-embedding-server
docker build -f /tmp/python-embedding-server/Dockerfile.grpc -t interview-me-embeddings /tmp/python-embedding-server
docker run --rm -d --name interview-me-embeddings -p 127.0.0.1:50051:50051 interview-me-embeddings
```

Set `DATABASE_URL` to the same database used for the import and `EMBEDDINGS_RPC_SERVER=127.0.0.1:50051`. With schemas 001 and 002 installed, backfill after importing or reimporting records:

```sh
go run ./cmd/backfill_embeddings
```

The backfill registers the active model and stores one vector per retrieval chunk. It can be rerun to fill missing vectors. The API embeds incoming queries with that same service; keep it running while searching. The default model produces 384-dimensional vectors. For a different model, use the same model for both backfill and query embedding, and check that its dimensions match the active model record. The gRPC service has no authentication, so the example binds its host port to loopback.

`POST /search/hybrid` returns a `status` alongside candidate chunks. `out_of_scope` is used for clear general-help requests before retrieval; `no_relevant_material` means even the nearest semantic match is too distant, and its `items` list is empty. `needs_evidence_check` means retrieval found plausible passages, **not** that they answer the question. The conservative distance cutoff is calibrated for the default MiniLM model; another model returns `uncalibrated_model` until its cutoff is evaluated. The answering layer must still check that a passage supports a proposed answer, especially for personal questions whose facts are absent from the corpus. Recheck the cutoff with labeled in-scope and off-topic questions as the corpus grows.

```sh
GOCACHE=/tmp/go-build go test ./...
```
