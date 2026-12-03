package embedmw

import (
	"context"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/csdesk/im-server/internal/llm"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Resolver builds the live upstream Embedding config.
// Priority: EMBED_UPSTREAM_* env > llm_settings.embed_* > safe chat-key reuse (non-DeepSeek).
// Chat provider never becomes the embedding transport — callers always hit this middleware.
type Resolver struct {
	pool *pgxpool.Pool
	base Config

	mu    sync.Mutex
	cache Config
	until time.Time
}

func NewResolver(pool *pgxpool.Pool, base Config) *Resolver {
	return &Resolver{pool: pool, base: base, cache: base}
}

func (r *Resolver) Current() Config {
	r.mu.Lock()
	defer r.mu.Unlock()
	if time.Now().Before(r.until) {
		return r.cache
	}
	cfg := r.resolve()
	r.cache = cfg
	r.until = time.Now().Add(2 * time.Second)
	return cfg
}

func (r *Resolver) Invalidate() {
	r.mu.Lock()
	r.until = time.Time{}
	r.mu.Unlock()
}

func (r *Resolver) resolve() Config {
	cfg := r.base

	envKey := strings.TrimSpace(os.Getenv("EMBED_UPSTREAM_KEY"))
	envBase := strings.TrimSpace(os.Getenv("EMBED_UPSTREAM_BASE"))
	envModel := strings.TrimSpace(os.Getenv("EMBED_UPSTREAM_MODEL"))

	dbBase, dbKey, dbModel, dbDim := r.loadDB()

	if envBase != "" {
		cfg.UpstreamBase = strings.TrimRight(envBase, "/")
	} else if dbBase != "" {
		cfg.UpstreamBase = strings.TrimRight(dbBase, "/")
	}
	if cfg.UpstreamBase == "" {
		cfg.UpstreamBase = "https://dashscope.aliyuncs.com/compatible-mode/v1"
	}

	if envKey != "" {
		cfg.UpstreamKey = envKey
	} else if dbKey != "" {
		cfg.UpstreamKey = dbKey
	}

	if envModel != "" {
		cfg.UpstreamModel = envModel
	} else if dbModel != "" {
		cfg.UpstreamModel = dbModel
	}
	if cfg.UpstreamModel == "" {
		cfg.UpstreamModel = "text-embedding-v2"
	}

	if dbDim > 0 {
		cfg.Dim = dbDim
	}
	if cfg.Dim <= 0 {
		cfg.Dim = 1536
	}

	// Never call DeepSeek (or any chat-only host) as an embedding upstream.
	if strings.Contains(strings.ToLower(cfg.UpstreamBase), "deepseek.com") {
		cfg.UpstreamBase = "https://dashscope.aliyuncs.com/compatible-mode/v1"
		if envKey == "" && dbKey == "" {
			cfg.UpstreamKey = ""
		}
	}
	return cfg
}

func (r *Resolver) loadDB() (base, key, model string, dim int) {
	if r.pool == nil {
		return "", "", "", 0
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	var embedBase, embedEnc, chatBase, chatEnc, embedModel string
	var embedDim int
	err := r.pool.QueryRow(ctx, `
		SELECT COALESCE(embed_api_base,''), COALESCE(embed_api_key_enc,''),
		       COALESCE(api_base,''), COALESCE(api_key_enc,''),
		       COALESCE(embed_model,''), COALESCE(embed_dim,1536)
		FROM llm_settings WHERE id='default'
	`).Scan(&embedBase, &embedEnc, &chatBase, &chatEnc, &embedModel, &embedDim)
	if err != nil {
		return "", "", "", 0
	}

	embedKey, _ := llm.Decrypt(embedEnc)
	chatKey, _ := llm.Decrypt(chatEnc)

	if env := strings.TrimSpace(os.Getenv("LLM_EMBED_API_KEY")); env != "" && embedKey == "" {
		embedKey = env
	}
	if env := strings.TrimSpace(os.Getenv("LLM_EMBED_API_BASE")); env != "" {
		embedBase = env
	}

	base = strings.TrimRight(strings.TrimSpace(embedBase), "/")
	key = strings.TrimSpace(embedKey)
	model = strings.TrimSpace(embedModel)
	dim = embedDim

	// Dedicated embed key wins; otherwise reuse chat key only when chat host is embed-capable
	// (same OpenAI-compatible embedding gateway — never DeepSeek chat host).
	if key == "" {
		chatBase = strings.TrimRight(strings.TrimSpace(chatBase), "/")
		if chatKey != "" && !strings.Contains(strings.ToLower(chatBase), "deepseek.com") {
			if base == "" || base == chatBase || strings.Contains(strings.ToLower(base), "dashscope") {
				key = chatKey
				if base == "" {
					base = chatBase
				}
			}
		}
	}
	return base, key, model, dim
}
