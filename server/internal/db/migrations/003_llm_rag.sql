-- Enable pgvector (idempotent when already created by ops)
CREATE EXTENSION IF NOT EXISTS vector;

CREATE TABLE IF NOT EXISTS llm_settings (
    id            TEXT PRIMARY KEY DEFAULT 'default',
    provider      TEXT NOT NULL DEFAULT 'openai_compatible',
    api_base      TEXT NOT NULL DEFAULT 'https://api.openai.com/v1',
    api_key_enc   TEXT NOT NULL DEFAULT '',
    chat_model    TEXT NOT NULL DEFAULT 'gpt-4o-mini',
    embed_model   TEXT NOT NULL DEFAULT 'text-embedding-3-small',
    embed_dim     INTEGER NOT NULL DEFAULT 1536,
    temperature   REAL NOT NULL DEFAULT 0.3,
    system_prompt TEXT NOT NULL DEFAULT '',
    enabled       BOOLEAN NOT NULL DEFAULT FALSE,
    updated_at    BIGINT NOT NULL DEFAULT 0
);

INSERT INTO llm_settings (id, system_prompt, updated_at)
VALUES (
    'default',
    '你是澄听智能客服助手。请基于提供的知识库片段回答用户问题，语气专业简洁。若资料不足，请明确说明并建议转人工。不要编造政策。',
    0
)
ON CONFLICT (id) DO NOTHING;

ALTER TABLE knowledge_docs
    ADD COLUMN IF NOT EXISTS embedding vector(1536),
    ADD COLUMN IF NOT EXISTS embedding_model TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS embedded_at BIGINT NOT NULL DEFAULT 0;

CREATE INDEX IF NOT EXISTS idx_kb_embedding_hnsw
    ON knowledge_docs
    USING hnsw (embedding vector_cosine_ops);
