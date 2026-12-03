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
	ID               string  `json:"id"`
	Provider         string  `json:"provider"`
	APIBase          string  `json:"apiBase"`
	APIKey           string  `json:"apiKey,omitempty"`
	APIKeyMasked     string  `json:"apiKeyMasked"`
	HasAPIKey        bool    `json:"hasApiKey"`
	EmbedAPIBase     string  `json:"embedApiBase"`
	EmbedAPIKey      string  `json:"embedApiKey,omitempty"`
	EmbedAPIKeyMasked string `json:"embedApiKeyMasked"`
	HasEmbedAPIKey   bool    `json:"hasEmbedApiKey"`
	ChatModel        string  `json:"chatModel"`
	EmbedModel       string  `json:"embedModel"`
	EmbedDim         int     `json:"embedDim"`
	Temperature      float64 `json:"temperature"`
	SystemPrompt     string  `json:"systemPrompt"`
	Enabled          bool    `json:"enabled"`
	UpdatedAt        int64   `json:"updatedAt"`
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
	var enc, embedEnc string
	err := s.pool.QueryRow(ctx, `
		SELECT id, provider, api_base, api_key_enc, COALESCE(embed_api_base,''), COALESCE(embed_api_key_enc,''),
		       chat_model, embed_model, embed_dim, temperature, system_prompt, enabled, updated_at
		FROM llm_settings WHERE id='default'
	`).Scan(
		&st.ID, &st.Provider, &st.APIBase, &enc, &st.EmbedAPIBase, &embedEnc,
		&st.ChatModel, &st.EmbedModel, &st.EmbedDim, &st.Temperature, &st.SystemPrompt, &st.Enabled, &st.UpdatedAt,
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
	if env := strings.TrimSpace(os.Getenv("LLM_PROVIDER")); env != "" {
		st.Provider = env
	}
	embedKey, _ := Decrypt(embedEnc)
	if env := strings.TrimSpace(os.Getenv("LLM_EMBED_API_KEY")); env != "" && embedKey == "" {
		embedKey = env
	}
	if env := strings.TrimSpace(os.Getenv("LLM_EMBED_API_BASE")); env != "" {
		st.EmbedAPIBase = env
	}

	st.APIKey = key
	st.HasAPIKey = key != ""
	st.APIKeyMasked = MaskKey(key)
	st.EmbedAPIKey = embedKey
	st.HasEmbedAPIKey = embedKey != ""
	st.EmbedAPIKeyMasked = MaskKey(embedKey)

	if envKey != "" {
		if v := strings.ToLower(strings.TrimSpace(os.Getenv("LLM_ENABLED"))); v == "0" || v == "false" || v == "off" {
			st.Enabled = false
		} else {
			st.Enabled = true
		}
	}
	if st.Provider == "" || st.Provider == "openai_compatible" {
		st.Provider = ProviderQwen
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
	cp.APIKey = ""
	cp.EmbedAPIKey = ""
	return cp
}

func (s *SettingsStore) GetSecret() Settings {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.cur
}

func (s *SettingsStore) Save(in Settings, updateKey, updateEmbedKey bool) (Settings, error) {
	ctx, cancel := s.ctx()
	defer cancel()

	cur := s.GetSecret()
	ApplyPreset(in.Provider, &in)

	enc := ""
	if updateKey {
		e, err := Encrypt(strings.TrimSpace(in.APIKey))
		if err != nil {
			return Settings{}, err
		}
		enc = e
	} else {
		var existing string
		_ = s.pool.QueryRow(ctx, `SELECT api_key_enc FROM llm_settings WHERE id='default'`).Scan(&existing)
		enc = existing
	}

	embedEnc := ""
	if updateEmbedKey {
		e, err := Encrypt(strings.TrimSpace(in.EmbedAPIKey))
		if err != nil {
			return Settings{}, err
		}
		embedEnc = e
	} else {
		var existing string
		_ = s.pool.QueryRow(ctx, `SELECT COALESCE(embed_api_key_enc,'') FROM llm_settings WHERE id='default'`).Scan(&existing)
		embedEnc = existing
	}

	if in.APIBase == "" {
		in.APIBase = "https://dashscope.aliyuncs.com/compatible-mode/v1"
	}
	if in.ChatModel == "" {
		in.ChatModel = "qwen-plus"
	}
	if in.EmbedModel == "" {
		in.EmbedModel = defaultEmbedModel
	}
	if in.EmbedDim <= 0 {
		in.EmbedDim = 1536
	}
	if in.EmbedAPIBase == "" || strings.Contains(strings.ToLower(in.EmbedAPIBase), "deepseek.com") {
		in.EmbedAPIBase = defaultEmbedBase
	}
	if in.SystemPrompt == "" {
		in.SystemPrompt = cur.SystemPrompt
	}
	now := time.Now().UnixMilli()

	_, err := s.pool.Exec(ctx, `
		UPDATE llm_settings SET
			provider=$2, api_base=$3, api_key_enc=$4,
			embed_api_base=$5, embed_api_key_enc=$6,
			chat_model=$7, embed_model=$8, embed_dim=$9,
			temperature=$10, system_prompt=$11, enabled=$12, updated_at=$13
		WHERE id=$1
	`, "default", in.Provider, strings.TrimRight(in.APIBase, "/"), enc,
		strings.TrimRight(in.EmbedAPIBase, "/"), embedEnc,
		in.ChatModel, in.EmbedModel, in.EmbedDim,
		in.Temperature, in.SystemPrompt, in.Enabled, now)
	if err != nil {
		return Settings{}, err
	}
	if err := s.Reload(); err != nil {
		return Settings{}, err
	}
	return s.Get(), nil
}
