CREATE TABLE embedding_models (
    id BIGSERIAL PRIMARY KEY,
    provider TEXT NOT NULL,
    model_name TEXT NOT NULL,
    dimensions INTEGER NOT NULL CHECK (dimensions > 0),
    distance_metric TEXT NOT NULL DEFAULT 'cosine'
        CHECK (distance_metric IN ('cosine', 'inner_product', 'l2')),
    normalize_embeddings BOOLEAN NOT NULL DEFAULT TRUE,
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (provider, model_name, dimensions)
);

CREATE TABLE interview_conversations (
    id BIGSERIAL PRIMARY KEY,
    source_item_id BIGINT NOT NULL UNIQUE,
    question TEXT NOT NULL,
    answer TEXT NOT NULL,
    language_code TEXT NOT NULL DEFAULT 'en',
    metadata JSONB NOT NULL DEFAULT '{}'::JSONB,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE conversation_turns (
    id BIGSERIAL PRIMARY KEY,
    conversation_id BIGINT NOT NULL REFERENCES interview_conversations(id) ON DELETE CASCADE,
    turn_index INTEGER NOT NULL CHECK (turn_index >= 0),
    speaker_role TEXT NOT NULL CHECK (speaker_role IN ('user', 'assistant', 'system')),
    content TEXT NOT NULL,
    token_count INTEGER CHECK (token_count IS NULL OR token_count >= 0),
    metadata JSONB NOT NULL DEFAULT '{}'::JSONB,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (conversation_id, turn_index)
);

CREATE TABLE retrieval_chunks (
    id BIGSERIAL PRIMARY KEY,
    conversation_id BIGINT NOT NULL REFERENCES interview_conversations(id) ON DELETE CASCADE,
    source_turn_id BIGINT REFERENCES conversation_turns(id) ON DELETE CASCADE,
    chunk_index INTEGER NOT NULL CHECK (chunk_index >= 0),
    chunk_kind TEXT NOT NULL CHECK (chunk_kind IN ('question', 'answer', 'window')),
    speaker_role TEXT NOT NULL CHECK (speaker_role IN ('user', 'assistant', 'system')),
    question_text TEXT NOT NULL,
    answer_text TEXT NOT NULL,
    chunk_text TEXT NOT NULL,
    search_text TEXT NOT NULL,
    token_count INTEGER CHECK (token_count IS NULL OR token_count >= 0),
    char_start INTEGER CHECK (char_start IS NULL OR char_start >= 0),
    char_end INTEGER CHECK (char_end IS NULL OR char_end >= 0),
    metadata JSONB NOT NULL DEFAULT '{}'::JSONB,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (conversation_id, chunk_index),
    CHECK (
        (char_start IS NULL AND char_end IS NULL)
        OR (char_start IS NOT NULL AND char_end IS NOT NULL AND char_start <= char_end)
    )
);

CREATE TABLE chunk_embeddings (
    chunk_id BIGINT NOT NULL REFERENCES retrieval_chunks(id) ON DELETE CASCADE,
    model_id BIGINT NOT NULL REFERENCES embedding_models(id) ON DELETE CASCADE,
    embedding vector NOT NULL,
    embedding_dimensions INTEGER NOT NULL CHECK (embedding_dimensions > 0),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (chunk_id, model_id),
    CHECK (vector_dims(embedding) = embedding_dimensions)
);

CREATE INDEX interview_conversations_created_at_idx
    ON interview_conversations (created_at DESC);

CREATE INDEX interview_conversations_metadata_gin_idx
    ON interview_conversations USING GIN (metadata);

CREATE INDEX conversation_turns_conversation_turn_idx
    ON conversation_turns (conversation_id, turn_index);

CREATE INDEX retrieval_chunks_conversation_chunk_idx
    ON retrieval_chunks (conversation_id, chunk_index);

CREATE INDEX retrieval_chunks_source_turn_idx
    ON retrieval_chunks (source_turn_id);

CREATE INDEX retrieval_chunks_chunk_kind_idx
    ON retrieval_chunks (chunk_kind, speaker_role);

CREATE INDEX retrieval_chunks_metadata_gin_idx
    ON retrieval_chunks USING GIN (metadata);

CREATE INDEX chunk_embeddings_model_idx
    ON chunk_embeddings (model_id, chunk_id);

CREATE INDEX retrieval_chunks_bm25_idx
    ON retrieval_chunks
    USING bm25 (
        id,
        (search_text::pdb.simple('stemmer=english')),
        (question_text::pdb.simple('stemmer=english')),
        (answer_text::pdb.simple('stemmer=english')),
        (chunk_kind::pdb.literal_normalized),
        (speaker_role::pdb.literal_normalized),
        metadata,
        conversation_id
    )
    WITH (key_field = 'id');

-- Create a model-specific ANN index after selecting an embedding model and dimension.
-- Example:
-- CREATE INDEX chunk_embeddings_model_1_hnsw_idx
--     ON chunk_embeddings
--     USING hnsw ((embedding::vector(1024)) vector_cosine_ops)
--     WHERE model_id = 1;
