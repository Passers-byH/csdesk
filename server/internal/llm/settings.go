package llm

import (
	"context"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

type Settings struct {
	ID           string  `json:"id"`
	Provider     string  `json:"provider"`
	APIBase      string  `json:"apiBase"`
	APIKey       string  `json:"apiKey,omitempty"`     // plaintext only in memory / write payload
	APIKeyMasked string  `json:"apiKeyMasked"`         // for API responses
	HasAPIKey    bool    `json:"hasApiKey"`
	ChatModel    string  `json:"chatModel"`
	EmbedModel   string  `json:"embedModel"`
	EmbedDim     int     `json:"embedDim"`
	Temperature  float64 `json:"temperature"`
	SystemPrompt string  `json:"systemPrompt"`
	Enabled      bool    `json:"enabled"`
	UpdatedAt    int64   `json:"updatedAt"`
}

type SettingsStore struct {
	pool *pgxpool.Pool
	mu   sync.RWMutex
	cur  Settings
}

func NewSettingsStore(pool *pgxpool.Pool) *SettingsStore {
	s := &SettingsStore{pool: pool}
	_ = s.Reload()
	return s
}

func (s *SettingsStore) ctx() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), 5*time.Second)
}

func (s *SettingsStore) Reload() error {
	ctx, cancel := s.ctx()
	defer cancel()
	var st Settings
	var enc string
	err := s.pool.QueryRow(ctx, `
		SELECT id, provider, api_base, api_key_enc, chat_model, embed_model, embed_dim,
		       temperature, system_prompt, enabled, updated_at
		FROM llm_settings WHERE id='default'
	`).Scan(
		&st.ID, &st.Provider, &st.APIBase, &enc, &st.ChatModel, &st.EmbedModel, &st.EmbedDim,
		&st.Temperature, &st.SystemPrompt, &st.Enabled, &st.UpdatedAt,
	)
	if err != nil {
		return err
	}
	key, _ := Decrypt(enc)
	envKey := strings.TrimSpace(os.Getenv("LLM_API_KEY"))
	if envKey != "" && key == "" {
		key = envKey
	}
	if env := strings.TrimSpace(os.Getenv("LLM_API_BASE")); env != "" {
		st.APIBase = env
	}
	st.APIKey = key
	st.HasAPIKey = key != ""
	st.APIKeyMasked = MaskKey(key)
	// Env key implies AI should be available unless explicitly disabled.
	if envKey != "" {
		if v := strings.ToLower(strings.TrimSpace(os.Getenv("LLM_ENABLED"))); v == "0" || v == "false" || v == "off" {
			st.Enabled = false
		} else {
			st.Enabled = true
		}
	}
	if st.EmbedDim <= 0 {
		st.EmbedDim = 1536
	}
	s.mu.Lock()
	s.cur = st
	s.mu.Unlock()
	return nil
}

func (s *SettingsStore) Get() Settings {
	s.mu.RLock()
	defer s.mu.RUnlock()
	cp := s.cur
	cp.APIKey = "" // never leak plaintext via Get for handlers that serialize
	return cp
}

func (s *SettingsStore) GetSecret() Settings {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.cur
}

func (s *SettingsStore) Save(in Settings, updateKey bool) (Settings, error) {
	ctx, cancel := s.ctx()
	defer cancel()

	cur := s.GetSecret()
	enc := ""
	if updateKey {
		e, err := Encrypt(strings.TrimSpace(in.APIKey))
		if err != nil {
			return Settings{}, err
		}
		enc = e
	} else {
		// keep existing encrypted key
		var existing string
		_ = s.pool.QueryRow(ctx, `SELECT api_key_enc FROM llm_settings WHERE id='default'`).Scan(&existing)
		enc = existing
	}

	if in.Provider == "" {
		in.Provider = "openai_compatible"
	}
	if in.APIBase == "" {
		in.APIBase = "https://api.openai.com/v1"
	}
	if in.ChatModel == "" {
		in.ChatModel = "gpt-4o-mini"
	}
	if in.EmbedModel == "" {
		in.EmbedModel = "text-embedding-3-small"
	}
	if in.EmbedDim <= 0 {
		in.EmbedDim = 1536
	}
	if in.SystemPrompt == "" {
		in.SystemPrompt = cur.SystemPrompt
	}
	now := time.Now().UnixMilli()

	_, err := s.pool.Exec(ctx, `
		UPDATE llm_settings SET
			provider=$2, api_base=$3, api_key_enc=$4, chat_model=$5, embed_model=$6,
			embed_dim=$7, temperature=$8, system_prompt=$9, enabled=$10, updated_at=$11
		WHERE id=$1
	`, "default", in.Provider, strings.TrimRight(in.APIBase, "/"), enc, in.ChatModel, in.EmbedModel,
		in.EmbedDim, in.Temperature, in.SystemPrompt, in.Enabled, now)
	if err != nil {
		return Settings{}, err
	}
	if err := s.Reload(); err != nil {
		return Settings{}, err
	}
	out := s.Get()
	return out, nil
}
