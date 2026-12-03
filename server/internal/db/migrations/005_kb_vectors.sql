-- Dedicated pgvector table owned by embed-middleware (also kept in sync with knowledge_docs).
CREATE EXTENSION IF NOT EXISTS vector;

CREATE TABLE IF NOT EXISTS kb_vectors (
    doc_id     TEXT PRIMARY KEY,
    title      TEXT NOT NULL DEFAULT '',
    category   TEXT NOT NULL DEFAULT 'general',
    content    TEXT NOT NULL DEFAULT '',
    tags       TEXT[] NOT NULL DEFAULT '{}',
    embedding  vector(1536),
    model      TEXT NOT NULL DEFAULT '',
    updated_at BIGINT NOT NULL DEFAULT 0
);

CREATE INDEX IF NOT EXISTS idx_kb_vectors_hnsw
    ON kb_vectors
    USING hnsw (embedding vector_cosine_ops);
