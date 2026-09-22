-- name: UpsertRetrievalChunk :one
INSERT INTO retrieval_chunks (
    conversation_id,
    source_turn_id,
    chunk_index,
    chunk_kind,
    speaker_role,
    question_text,
    answer_text,
    chunk_text,
    search_text,
    token_count,
    char_start,
    char_end,
    metadata
)
VALUES (
    sqlc.arg(conversation_id)::bigint,
    sqlc.narg(source_turn_id)::bigint,
    sqlc.arg(chunk_index)::integer,
    sqlc.arg(chunk_kind)::text,
    sqlc.arg(speaker_role)::text,
    sqlc.arg(question_text)::text,
    sqlc.arg(answer_text)::text,
    sqlc.arg(chunk_text)::text,
    sqlc.arg(search_text)::text,
    sqlc.narg(token_count)::integer,
    sqlc.narg(char_start)::integer,
    sqlc.narg(char_end)::integer,
    sqlc.arg(metadata)::jsonb
)
ON CONFLICT (conversation_id, chunk_index) DO UPDATE
SET
    source_turn_id = EXCLUDED.source_turn_id,
    chunk_kind = EXCLUDED.chunk_kind,
    speaker_role = EXCLUDED.speaker_role,
    question_text = EXCLUDED.question_text,
    answer_text = EXCLUDED.answer_text,
    chunk_text = EXCLUDED.chunk_text,
    search_text = EXCLUDED.search_text,
    token_count = EXCLUDED.token_count,
    char_start = EXCLUDED.char_start,
    char_end = EXCLUDED.char_end,
    metadata = EXCLUDED.metadata
RETURNING
    id,
    conversation_id,
    source_turn_id,
    chunk_index,
    chunk_kind,
    speaker_role,
    question_text,
    answer_text,
    chunk_text,
    search_text,
    token_count,
    char_start,
    char_end,
    metadata,
    created_at;

-- name: DeleteRetrievalChunksForConversation :exec
DELETE FROM retrieval_chunks
WHERE conversation_id = sqlc.arg(conversation_id)::bigint;
