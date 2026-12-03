package embedmw

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

type Doc struct {
	ID       string   `json:"doc_id"`
	Title    string   `json:"title"`
	Category string   `json:"category"`
	Content  string   `json:"content"`
	Tags     []string `json:"tags"`
}

type Hit struct {
	DocID    string   `json:"doc_id"`
	Title    string   `json:"title"`
	Category string   `json:"category"`
	Content  string   `json:"content"`
	Tags     []string `json:"tags"`
	Score    float64  `json:"score"`
}

type Store struct {
	pool *pgxpool.Pool
	cfg  Config
}

func NewStore(pool *pgxpool.Pool, cfg Config) *Store {
	return &Store{pool: pool, cfg: cfg}
}

func (s *Store) EnsureSchema(ctx context.Context) error {
	_, err := s.pool.Exec(ctx, `CREATE EXTENSION IF NOT EXISTS vector`)
	if err != nil {
		return err
	}
	_, err = s.pool.Exec(ctx, fmt.Sprintf(`
		CREATE TABLE IF NOT EXISTS kb_vectors (
			doc_id TEXT PRIMARY KEY,
			title TEXT NOT NULL DEFAULT '',
			category TEXT NOT NULL DEFAULT 'general',
			content TEXT NOT NULL DEFAULT '',
			tags TEXT[] NOT NULL DEFAULT '{}',
			embedding vector(%d),
			model TEXT NOT NULL DEFAULT '',
			updated_at BIGINT NOT NULL DEFAULT 0
		)`, s.cfg.Dim))
	if err != nil {
		return err
	}
	_, err = s.pool.Exec(ctx, `
		CREATE INDEX IF NOT EXISTS idx_kb_vectors_hnsw
		ON kb_vectors USING hnsw (embedding vector_cosine_ops)`)
	return err
}

func (s *Store) Counts(ctx context.Context) (total, embedded int, err error) {
	err = s.pool.QueryRow(ctx, `SELECT COUNT(*), COUNT(embedding) FROM kb_vectors`).Scan(&total, &embedded)
	return
}

func (s *Store) Index(ctx context.Context, doc Doc, vec []float32, model string) error {
	if doc.Tags == nil {
		doc.Tags = []string{}
	}
	if model == "" {
		model = s.cfg.ModelName()
	}
	now := time.Now().UnixMilli()
	lit := FormatVector(vec)
	_, err := s.pool.Exec(ctx, `
		INSERT INTO kb_vectors (doc_id, title, category, content, tags, embedding, model, updated_at)
		VALUES ($1,$2,$3,$4,$5,$6::vector,$7,$8)
		ON CONFLICT (doc_id) DO UPDATE SET
			title=EXCLUDED.title,
			category=EXCLUDED.category,
			content=EXCLUDED.content,
			tags=EXCLUDED.tags,
			embedding=EXCLUDED.embedding,
			model=EXCLUDED.model,
			updated_at=EXCLUDED.updated_at
	`, doc.ID, doc.Title, doc.Category, doc.Content, doc.Tags, lit, model, now)
	if err != nil {
		return err
	}
	_, err = s.pool.Exec(ctx, `
		UPDATE knowledge_docs
		SET embedding=$2::vector, embedding_model=$3, embedded_at=$4
		WHERE id=$1
	`, doc.ID, lit, model, now)
	return err
}

func (s *Store) Delete(ctx context.Context, docID string) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM kb_vectors WHERE doc_id=$1`, docID)
	if err != nil {
		return err
	}
	_, err = s.pool.Exec(ctx, `
		UPDATE knowledge_docs SET embedding=NULL, embedding_model='', embedded_at=0 WHERE id=$1
	`, docID)
	return err
}

func (s *Store) Search(ctx context.Context, vec []float32, topK int) ([]Hit, error) {
	lit := FormatVector(vec)
	rows, err := s.pool.Query(ctx, `
		SELECT doc_id, title, category, content, tags,
		       1 - (embedding <=> $1::vector) AS score
		FROM kb_vectors
		WHERE embedding IS NOT NULL
		ORDER BY embedding <=> $1::vector
		LIMIT $2
	`, lit, topK)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var hits []Hit
	for rows.Next() {
		var h Hit
		var tags []string
		var score float64
		if err := rows.Scan(&h.DocID, &h.Title, &h.Category, &h.Content, &tags, &score); err != nil {
			continue
		}
		if score < 0.15 {
			continue
		}
		if tags == nil {
			tags = []string{}
		}
		h.Tags = tags
		h.Score = score
		hits = append(hits, h)
	}
	if hits == nil {
		hits = []Hit{}
	}
	return hits, nil
}

func (s *Store) ListEnabledDocs(ctx context.Context) ([]Doc, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, title, category, content, COALESCE(tags, '{}')
		FROM knowledge_docs WHERE enabled=TRUE
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var docs []Doc
	for rows.Next() {
		var d Doc
		var tags []string
		if err := rows.Scan(&d.ID, &d.Title, &d.Category, &d.Content, &tags); err != nil {
			continue
		}
		if tags == nil {
			tags = []string{}
		}
		d.Tags = tags
		docs = append(docs, d)
	}
	return docs, nil
}
