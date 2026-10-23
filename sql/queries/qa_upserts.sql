-- name: GetQuestionAnswerPairForImport :one
SELECT
    conversations.id,
    conversations.question,
    conversations.answer,
    (
        SELECT COUNT(*)::integer
        FROM retrieval_chunks
        WHERE conversation_id = conversations.id
    ) AS chunk_count
FROM interview_conversations AS conversations
WHERE conversations.source_item_id = $1
FOR UPDATE OF conversations;

-- name: UpsertQuestionAnswerPair :one
WITH upserted_conversation AS (
    INSERT INTO interview_conversations (
        source_item_id,
        question,
        answer,
        language_code,
        metadata
    )
    VALUES (
        $1,
        $2,
        $3,
        'en',
        '{}'::jsonb
    )
    ON CONFLICT (source_item_id) DO UPDATE
    SET
        question = EXCLUDED.question,
        answer = EXCLUDED.answer,
        updated_at = NOW()
    RETURNING
        id,
        source_item_id,
        question,
        answer,
        language_code,
        metadata,
        created_at,
        updated_at
),
upsert_question_turn AS (
    INSERT INTO conversation_turns (
        conversation_id,
        turn_index,
        speaker_role,
        content,
        token_count,
        metadata
    )
    SELECT
        id,
        0,
        'user',
        question,
        NULL,
        '{}'::jsonb
    FROM upserted_conversation
    ON CONFLICT (conversation_id, turn_index) DO UPDATE
    SET
        speaker_role = EXCLUDED.speaker_role,
        content = EXCLUDED.content
    RETURNING conversation_id
),
upsert_answer_turn AS (
    INSERT INTO conversation_turns (
        conversation_id,
        turn_index,
        speaker_role,
        content,
        token_count,
        metadata
    )
    SELECT
        id,
        1,
        'assistant',
        answer,
        NULL,
        '{}'::jsonb
    FROM upserted_conversation
    ON CONFLICT (conversation_id, turn_index) DO UPDATE
    SET
        speaker_role = EXCLUDED.speaker_role,
        content = EXCLUDED.content
    RETURNING conversation_id
)
SELECT
    id,
    source_item_id,
    question,
    answer,
    language_code,
    metadata,
    created_at,
    updated_at
FROM upserted_conversation;
