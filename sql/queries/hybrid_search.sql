-- name: GetActiveEmbeddingModel :one
SELECT
    id,
    provider,
    model_name,
    dimensions,
    distance_metric,
    normalize_embeddings,
    is_active,
    created_at
FROM embedding_models
WHERE is_active = TRUE
ORDER BY created_at DESC, id DESC
LIMIT 1;

-- name: HybridSearchRetrievalChunks :many
WITH lexical_chunk_candidates AS (
    SELECT
        chunks.id AS lexical_chunk_id,
        chunks.conversation_id,
        pdb.score(chunks.id) AS lexical_score,
        ROW_NUMBER() OVER (
            PARTITION BY chunks.conversation_id
            ORDER BY pdb.score(chunks.id) DESC, chunks.id ASC
        )::integer AS conversation_chunk_rank
    FROM retrieval_chunks AS chunks
    WHERE
        (chunks.question_text ||| sqlc.arg(query_text)::text)
        OR (chunks.search_text ||| sqlc.arg(query_text)::text)
),
lexical_candidates AS (
    SELECT
        lexical_chunk_candidates.conversation_id,
        lexical_chunk_candidates.lexical_chunk_id,
        lexical_chunk_candidates.lexical_score,
        ROW_NUMBER() OVER (
            ORDER BY lexical_chunk_candidates.lexical_score DESC, lexical_chunk_candidates.lexical_chunk_id ASC
        )::integer AS lexical_rank
    FROM lexical_chunk_candidates
    WHERE conversation_chunk_rank = 1
    ORDER BY lexical_chunk_candidates.lexical_score DESC, lexical_chunk_candidates.lexical_chunk_id ASC
    LIMIT sqlc.arg(candidate_limit)::integer
),
semantic_chunk_candidates AS (
    SELECT
        chunks.id AS semantic_chunk_id,
        chunks.conversation_id,
        (embeddings.embedding <=> sqlc.arg(query_embedding)::text::vector)::double precision AS semantic_distance,
        ROW_NUMBER() OVER (
            PARTITION BY chunks.conversation_id
            ORDER BY embeddings.embedding <=> sqlc.arg(query_embedding)::text::vector ASC, chunks.id ASC
        )::integer AS conversation_chunk_rank
    FROM retrieval_chunks AS chunks
    JOIN chunk_embeddings AS embeddings
        ON embeddings.chunk_id = chunks.id
    WHERE embeddings.model_id = sqlc.arg(model_id)::bigint
),
semantic_candidates AS (
    SELECT
        semantic_chunk_candidates.conversation_id,
        semantic_chunk_candidates.semantic_chunk_id,
        semantic_chunk_candidates.semantic_distance,
        ROW_NUMBER() OVER (
            ORDER BY semantic_chunk_candidates.semantic_distance ASC, semantic_chunk_candidates.semantic_chunk_id ASC
        )::integer AS semantic_rank
    FROM semantic_chunk_candidates
    WHERE conversation_chunk_rank = 1
    ORDER BY semantic_chunk_candidates.semantic_distance ASC, semantic_chunk_candidates.semantic_chunk_id ASC
    LIMIT sqlc.arg(candidate_limit)::integer
),
fused_conversations AS (
    SELECT
        COALESCE(lexical_candidates.conversation_id, semantic_candidates.conversation_id) AS conversation_id,
        lexical_candidates.lexical_chunk_id,
        semantic_candidates.semantic_chunk_id,
        COALESCE(lexical_candidates.lexical_rank, 0)::integer AS lexical_rank,
        COALESCE(semantic_candidates.semantic_rank, 0)::integer AS semantic_rank,
        COALESCE(lexical_candidates.lexical_score, 0)::double precision AS lexical_score,
        COALESCE(semantic_candidates.semantic_distance, 2.0)::double precision AS semantic_distance,
        (
            CASE
                WHEN lexical_candidates.lexical_rank IS NULL THEN 0.0
                ELSE 1.0 / (sqlc.arg(rrf_k)::double precision + lexical_candidates.lexical_rank::double precision)
            END
            +
            CASE
                WHEN semantic_candidates.semantic_rank IS NULL THEN 0.0
                ELSE 1.0 / (sqlc.arg(rrf_k)::double precision + semantic_candidates.semantic_rank::double precision)
            END
        )::double precision AS hybrid_score
    FROM lexical_candidates
    FULL OUTER JOIN semantic_candidates
        ON semantic_candidates.conversation_id = lexical_candidates.conversation_id
),
conversation_results AS (
    SELECT
        snippet.id AS chunk_id,
        fused_conversations.conversation_id,
        conversations.source_item_id,
        snippet.chunk_index,
        snippet.chunk_kind,
        snippet.speaker_role,
        snippet.question_text,
        snippet.answer_text,
        snippet.chunk_text,
        fused_conversations.lexical_rank,
        fused_conversations.semantic_rank,
        fused_conversations.lexical_score,
        fused_conversations.semantic_distance,
        fused_conversations.hybrid_score
    FROM fused_conversations
    JOIN interview_conversations AS conversations
        ON conversations.id = fused_conversations.conversation_id
    JOIN LATERAL (
        SELECT
            chunks.id,
            chunks.chunk_index,
            chunks.chunk_kind,
            chunks.speaker_role,
            chunks.question_text,
            chunks.answer_text,
            chunks.chunk_text
        FROM retrieval_chunks AS chunks
        WHERE chunks.conversation_id = fused_conversations.conversation_id
        ORDER BY
            CASE
                WHEN chunks.chunk_kind = 'answer' AND chunks.id = fused_conversations.lexical_chunk_id THEN 0
                WHEN chunks.chunk_kind = 'answer' AND chunks.id = fused_conversations.semantic_chunk_id THEN 1
                WHEN chunks.chunk_kind = 'answer' THEN 2
                WHEN chunks.id = fused_conversations.lexical_chunk_id THEN 3
                WHEN chunks.id = fused_conversations.semantic_chunk_id THEN 4
                ELSE 5
            END,
            chunks.chunk_index ASC,
            chunks.id ASC
        LIMIT 1
    ) AS snippet
        ON TRUE
)
SELECT
    chunk_id,
    conversation_id,
    source_item_id,
    chunk_index,
    chunk_kind,
    speaker_role,
    question_text,
    answer_text,
    chunk_text,
    lexical_rank,
    semantic_rank,
    lexical_score,
    semantic_distance,
    hybrid_score
FROM conversation_results
ORDER BY hybrid_score DESC, lexical_score DESC, semantic_distance ASC, conversation_id ASC
LIMIT sqlc.arg(limit_count)::integer;
