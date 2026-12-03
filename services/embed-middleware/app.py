"""
CSDesk Embedding Middleware
---------------------------
Third-party style vector compute service:
- Computes embeddings via upstream OpenAI-compatible API (Qwen DashScope by default)
- Persists / searches vectors in PostgreSQL + pgvector
- Consumes optional Redis jobs for async index/reindex
"""

from __future__ import annotations

import hashlib
import json
import math
import os
import re
import threading
import time
from typing import Any

import httpx
import psycopg
from fastapi import FastAPI, HTTPException
from pydantic import BaseModel, Field

DATABASE_URL = os.getenv(
    "DATABASE_URL",
    "postgres://csdesk:csdesk@127.0.0.1:5432/csdesk?sslmode=disable",
)
REDIS_URL = os.getenv("REDIS_URL", "redis://127.0.0.1:6379/0")
UPSTREAM_EMBED_BASE = os.getenv(
    "EMBED_UPSTREAM_BASE",
    "https://dashscope.aliyuncs.com/compatible-mode/v1",
).rstrip("/")
UPSTREAM_EMBED_KEY = os.getenv("EMBED_UPSTREAM_KEY", os.getenv("LLM_API_KEY", ""))
UPSTREAM_EMBED_MODEL = os.getenv("EMBED_UPSTREAM_MODEL", "text-embedding-v2")
EMBED_DIM = int(os.getenv("EMBED_DIM", "1536"))
ALLOW_LOCAL_EMBED = os.getenv("EMBED_ALLOW_LOCAL", "1") not in ("0", "false", "False")
LISTEN_HOST = os.getenv("EMBED_HOST", "0.0.0.0")
LISTEN_PORT = int(os.getenv("EMBED_PORT", "3861"))

app = FastAPI(title="CSDesk Embed Middleware", version="1.0.0")
_TOKEN_RE = re.compile(r"[\u4e00-\u9fff]|[A-Za-z0-9_]+")


def db_connect():
    return psycopg.connect(DATABASE_URL)


def format_vector(vec: list[float]) -> str:
    return "[" + ",".join(str(float(x)) for x in vec) + "]"


def ensure_schema() -> None:
    with db_connect() as conn:
        with conn.cursor() as cur:
            cur.execute("CREATE EXTENSION IF NOT EXISTS vector")
            cur.execute(
                """
                CREATE TABLE IF NOT EXISTS kb_vectors (
                    doc_id TEXT PRIMARY KEY,
                    title TEXT NOT NULL DEFAULT '',
                    category TEXT NOT NULL DEFAULT 'general',
                    content TEXT NOT NULL DEFAULT '',
                    tags TEXT[] NOT NULL DEFAULT '{}',
                    embedding vector(%s),
                    model TEXT NOT NULL DEFAULT '',
                    updated_at BIGINT NOT NULL DEFAULT 0
                )
                """
                % EMBED_DIM
            )
            cur.execute(
                """
                CREATE INDEX IF NOT EXISTS idx_kb_vectors_hnsw
                ON kb_vectors USING hnsw (embedding vector_cosine_ops)
                """
            )
        conn.commit()


def _local_embed(text: str) -> list[float]:
    """Deterministic sparse hashing embedder used when upstream key is absent."""
    vec = [0.0] * EMBED_DIM
    tokens = _TOKEN_RE.findall(text.lower())
    if not tokens:
        tokens = ["empty"]
    for tok in tokens:
        digest = hashlib.sha256(tok.encode("utf-8")).digest()
        idx = int.from_bytes(digest[:4], "little") % EMBED_DIM
        sign = 1.0 if digest[4] % 2 == 0 else -1.0
        weight = 1.0 + (digest[5] / 255.0)
        vec[idx] += sign * weight
        # bigrams for Chinese/Latin continuity
        if len(tok) >= 2:
            for i in range(len(tok) - 1):
                bg = tok[i : i + 2]
                d2 = hashlib.sha256(bg.encode("utf-8")).digest()
                j = int.from_bytes(d2[:4], "little") % EMBED_DIM
                s2 = 1.0 if d2[4] % 2 == 0 else -1.0
                vec[j] += 0.5 * s2
    norm = math.sqrt(sum(v * v for v in vec)) or 1.0
    return [v / norm for v in vec]


def embed_texts(texts: list[str]) -> list[list[float]]:
    if not UPSTREAM_EMBED_KEY:
        if not ALLOW_LOCAL_EMBED:
            raise HTTPException(
                status_code=503,
                detail="EMBED_UPSTREAM_KEY / LLM_API_KEY not configured for embedding middleware",
            )
        return [_local_embed(t) for t in texts]

    payload = {"model": UPSTREAM_EMBED_MODEL, "input": texts if len(texts) > 1 else texts[0]}
    with httpx.Client(timeout=60.0) as client:
        resp = client.post(
            f"{UPSTREAM_EMBED_BASE}/embeddings",
            headers={
                "Authorization": f"Bearer {UPSTREAM_EMBED_KEY}",
                "Content-Type": "application/json",
            },
            json=payload,
        )
    if resp.status_code >= 300:
        raise HTTPException(status_code=502, detail=f"upstream embed http {resp.status_code}: {resp.text[:300]}")
    data = resp.json()
    if data.get("error"):
        raise HTTPException(status_code=502, detail=str(data["error"]))
    rows = data.get("data") or []
    if not rows:
        raise HTTPException(status_code=502, detail="upstream embed empty")
    rows = sorted(rows, key=lambda r: r.get("index", 0))
    out: list[list[float]] = []
    for row in rows:
        vec = row.get("embedding") or []
        if len(vec) != EMBED_DIM:
            raise HTTPException(
                status_code=502,
                detail=f"embed dim mismatch got {len(vec)} want {EMBED_DIM}",
            )
        out.append([float(x) for x in vec])
    return out


def active_model_name() -> str:
    if UPSTREAM_EMBED_KEY:
        return UPSTREAM_EMBED_MODEL
    return "local-hashing-v1"


class EmbedIn(BaseModel):
    input: str | list[str]
    model: str | None = None


class IndexIn(BaseModel):
    doc_id: str
    title: str = ""
    category: str = "general"
    content: str = ""
    tags: list[str] = Field(default_factory=list)


class SearchIn(BaseModel):
    query: str
    top_k: int = 5


@app.on_event("startup")
def on_startup() -> None:
    ensure_schema()
    t = threading.Thread(target=redis_worker_loop, name="embed-redis-worker", daemon=True)
    t.start()


@app.get("/health")
def health() -> dict[str, Any]:
    ready = bool(UPSTREAM_EMBED_KEY) or ALLOW_LOCAL_EMBED
    with db_connect() as conn:
        with conn.cursor() as cur:
            cur.execute("SELECT COUNT(*), COUNT(embedding) FROM kb_vectors")
            total, embedded = cur.fetchone()
    return {
        "ok": True,
        "service": "embed-middleware",
        "upstream": UPSTREAM_EMBED_BASE if UPSTREAM_EMBED_KEY else "local",
        "model": active_model_name(),
        "dim": EMBED_DIM,
        "ready": ready,
        "mode": "upstream" if UPSTREAM_EMBED_KEY else "local",
        "vectors": {"total": total, "embedded": embedded},
    }


@app.post("/v1/embeddings")
def embeddings(body: EmbedIn) -> dict[str, Any]:
    texts = body.input if isinstance(body.input, list) else [body.input]
    texts = [t.strip() for t in texts if str(t).strip()]
    if not texts:
        raise HTTPException(status_code=400, detail="empty input")
    vecs = embed_texts(texts)
    return {
        "object": "list",
        "model": body.model or active_model_name(),
        "data": [{"object": "embedding", "index": i, "embedding": v} for i, v in enumerate(vecs)],
    }


@app.post("/v1/index")
def index_doc(body: IndexIn) -> dict[str, Any]:
    text = "\n".join(x for x in [body.title, body.content, " ".join(body.tags)] if x)
    vec = embed_texts([text])[0]
    now = int(time.time() * 1000)
    with db_connect() as conn:
        with conn.cursor() as cur:
            cur.execute(
                """
                INSERT INTO kb_vectors (doc_id, title, category, content, tags, embedding, model, updated_at)
                VALUES (%s,%s,%s,%s,%s,%s::vector,%s,%s)
                ON CONFLICT (doc_id) DO UPDATE SET
                    title=EXCLUDED.title,
                    category=EXCLUDED.category,
                    content=EXCLUDED.content,
                    tags=EXCLUDED.tags,
                    embedding=EXCLUDED.embedding,
                    model=EXCLUDED.model,
                    updated_at=EXCLUDED.updated_at
                """,
                (
                    body.doc_id,
                    body.title,
                    body.category,
                    body.content,
                    body.tags or [],
                    format_vector(vec),
                    active_model_name(),
                    now,
                ),
            )
            # Keep legacy knowledge_docs.embedding in sync when present.
            cur.execute(
                """
                UPDATE knowledge_docs
                SET embedding=%s::vector, embedding_model=%s, embedded_at=%s
                WHERE id=%s
                """,
                (format_vector(vec), active_model_name(), now, body.doc_id),
            )
        conn.commit()
    return {"ok": True, "doc_id": body.doc_id, "model": active_model_name(), "dim": EMBED_DIM}


@app.delete("/v1/index/{doc_id}")
def delete_doc(doc_id: str) -> dict[str, Any]:
    with db_connect() as conn:
        with conn.cursor() as cur:
            cur.execute("DELETE FROM kb_vectors WHERE doc_id=%s", (doc_id,))
            cur.execute(
                "UPDATE knowledge_docs SET embedding=NULL, embedding_model='', embedded_at=0 WHERE id=%s",
                (doc_id,),
            )
        conn.commit()
    return {"ok": True, "doc_id": doc_id}


@app.post("/v1/search")
def search(body: SearchIn) -> dict[str, Any]:
    q = body.query.strip()
    if not q:
        return {"hits": []}
    top_k = max(1, min(body.top_k, 20))
    vec = embed_texts([q])[0]
    with db_connect() as conn:
        with conn.cursor() as cur:
            cur.execute(
                """
                SELECT doc_id, title, category, content, tags,
                       1 - (embedding <=> %s::vector) AS score
                FROM kb_vectors
                WHERE embedding IS NOT NULL
                ORDER BY embedding <=> %s::vector
                LIMIT %s
                """,
                (format_vector(vec), format_vector(vec), top_k),
            )
            rows = cur.fetchall()
    hits = []
    for doc_id, title, category, content, tags, score in rows:
        if score is None or float(score) < 0.15:
            continue
        hits.append(
            {
                "doc_id": doc_id,
                "title": title,
                "category": category,
                "content": content,
                "tags": list(tags or []),
                "score": float(score),
            }
        )
    return {"hits": hits, "model": active_model_name()}


@app.post("/v1/reindex")
def reindex() -> dict[str, Any]:
    with db_connect() as conn:
        with conn.cursor() as cur:
            cur.execute(
                "SELECT id, title, category, content, COALESCE(tags,'{}') FROM knowledge_docs WHERE enabled=TRUE"
            )
            docs = cur.fetchall()
    ok = 0
    failed = 0
    errors: list[str] = []
    for doc_id, title, category, content, tags in docs:
        try:
            index_doc(
                IndexIn(
                    doc_id=doc_id,
                    title=title or "",
                    category=category or "general",
                    content=content or "",
                    tags=list(tags or []),
                )
            )
            ok += 1
        except Exception as exc:  # noqa: BLE001
            failed += 1
            if len(errors) < 8:
                errors.append(f"{title or doc_id}: {exc}")
    return {"ok": ok, "failed": failed, "errors": errors}


def redis_worker_loop() -> None:
    try:
        import redis
    except Exception:
        return
    try:
        r = redis.Redis.from_url(REDIS_URL, decode_responses=True)
        r.ping()
    except Exception as exc:  # noqa: BLE001
        print(f"[embed-middleware] redis unavailable: {exc}", flush=True)
        return
    print("[embed-middleware] redis worker listening on embed:jobs", flush=True)
    while True:
        try:
            item = r.blpop("embed:jobs", timeout=5)
            if not item:
                continue
            _, raw = item
            job = json.loads(raw)
            action = job.get("action")
            if action == "reindex":
                reindex()
            elif action == "index":
                index_doc(IndexIn(**job["doc"]))
            elif action == "delete" and job.get("doc_id"):
                delete_doc(job["doc_id"])
        except Exception as exc:  # noqa: BLE001
            print(f"[embed-middleware] job error: {exc}", flush=True)
            time.sleep(0.5)


if __name__ == "__main__":
    import uvicorn

    uvicorn.run("app:app", host=LISTEN_HOST, port=LISTEN_PORT, reload=False)
