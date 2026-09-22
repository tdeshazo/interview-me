-- name: UpsertEmbeddingModel :one
INSERT INTO embedding_models (
    provider,
    model_name,
    dimensions,
    distance_metric,
    normalize_embeddings,
    is_active
)
VALUES (
    sqlc.arg(provider)::text,
    sqlc.arg(model_name)::text,
    sqlc.arg(dimensions)::integer,
    sqlc.arg(distance_metric)::text,
    sqlc.arg(normalize_embeddings)::boolean,
    TRUE
)
ON CONFLICT (provider, model_name, dimensions) DO UPDATE
SET
    distance_metric = EXCLUDED.distance_metric,
    normalize_embeddings = EXCLUDED.normalize_embeddings,
    is_active = TRUE
RETURNING
    id,
    provider,
    model_name,
    dimensions,
    distance_metric,
    normalize_embeddings,
    is_active,
    created_at;

-- name: GetFirstRetrievalChunkForEmbeddingBackfill :one
SELECT
    id,
    search_text
FROM retrieval_chunks
ORDER BY id
LIMIT 1;

-- name: ListRetrievalChunksMissingEmbedding :many
SELECT
    chunks.id,
    chunks.search_text
FROM retrieval_chunks AS chunks
LEFT JOIN chunk_embeddings AS embeddings
    ON embeddings.chunk_id = chunks.id
   AND embeddings.model_id = sqlc.arg(model_id)::bigint
WHERE embeddings.chunk_id IS NULL
ORDER BY chunks.id
LIMIT sqlc.arg(limit_count)::integer;

-- name: UpsertChunkEmbedding :exec
INSERT INTO chunk_embeddings (
    chunk_id,
    model_id,
    embedding,
    embedding_dimensions
)
VALUES (
    sqlc.arg(chunk_id)::bigint,
    sqlc.arg(model_id)::bigint,
    sqlc.arg(embedding)::text::vector,
    sqlc.arg(embedding_dimensions)::integer
)
ON CONFLICT (chunk_id, model_id) DO UPDATE
SET
    embedding = EXCLUDED.embedding,
    embedding_dimensions = EXCLUDED.embedding_dimensions,
    created_at = NOW();
