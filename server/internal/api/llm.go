package api

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/csdesk/im-server/internal/llm"
)

func (s *Server) handleLLMSettings(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.requireAuth(w, r, "admin"); !ok {
		return
	}
	if s.LLMSettings == nil {
		writeJSON(w, 500, map[string]string{"error": "llm settings unavailable"})
		return
	}
	switch r.Method {
	case http.MethodGet:
		writeJSON(w, 200, map[string]any{
			"settings": s.LLMSettings.Get(),
			"presets":  llm.Presets(),
		})
	case http.MethodPut:
		var body struct {
			Provider         string  `json:"provider"`
			APIBase          string  `json:"apiBase"`
			APIKey           string  `json:"apiKey"`
			EmbedAPIBase     string  `json:"embedApiBase"`
			EmbedAPIKey      string  `json:"embedApiKey"`
			ChatModel        string  `json:"chatModel"`
			EmbedModel       string  `json:"embedModel"`
			EmbedDim         int     `json:"embedDim"`
			Temperature      float64 `json:"temperature"`
			SystemPrompt     string  `json:"systemPrompt"`
			Enabled          bool    `json:"enabled"`
			ClearAPIKey      bool    `json:"clearApiKey"`
			ClearEmbedAPIKey bool    `json:"clearEmbedApiKey"`
		}
		if err := readJSON(r, &body); err != nil {
			writeJSON(w, 400, map[string]string{"error": "invalid json"})
			return
		}
		updateKey := body.ClearAPIKey || strings.TrimSpace(body.APIKey) != ""
		updateEmbedKey := body.ClearEmbedAPIKey || strings.TrimSpace(body.EmbedAPIKey) != ""
		in := llm.Settings{
			Provider:     body.Provider,
			APIBase:      strings.TrimSpace(body.APIBase),
			APIKey:       strings.TrimSpace(body.APIKey),
			EmbedAPIBase: strings.TrimSpace(body.EmbedAPIBase),
			EmbedAPIKey:  strings.TrimSpace(body.EmbedAPIKey),
			ChatModel:    strings.TrimSpace(body.ChatModel),
			EmbedModel:   strings.TrimSpace(body.EmbedModel),
			EmbedDim:     body.EmbedDim,
			Temperature:  body.Temperature,
			SystemPrompt: body.SystemPrompt,
			Enabled:      body.Enabled,
		}
		if body.ClearAPIKey {
			in.APIKey = ""
		}
		if body.ClearEmbedAPIKey {
			in.EmbedAPIKey = ""
		}
		out, err := s.LLMSettings.Save(in, updateKey, updateEmbedKey)
		if err != nil {
			writeJSON(w, 500, map[string]string{"error": err.Error()})
			return
		}
		// Notify embed-middleware to refresh third-party upstream from llm_settings.
		if s.Bus != nil {
			ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
			_ = s.Bus.EnqueueEmbed(ctx, map[string]any{"action": "reload"})
			cancel()
		}
		writeJSON(w, 200, map[string]any{
			"settings": out,
			"presets":  llm.Presets(),
		})
	default:
		writeJSON(w, 405, map[string]string{"error": "method not allowed"})
	}
}

func (s *Server) handleLLMTest(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.requireAuth(w, r, "admin"); !ok {
		return
	}
	if r.Method != http.MethodPost {
		writeJSON(w, 405, map[string]string{"error": "method not allowed"})
		return
	}
	if s.LLM == nil || !s.LLM.Ready() {
		writeJSON(w, 400, map[string]string{"error": "请先启用并配置有效的 API 密钥"})
		return
	}
	ctx := r.Context()
	answer, err := s.LLM.Chat(ctx, "你是连通性检测助手，只用一句话回复。", "请回复：澄听大模型已连通")
	if err != nil {
		writeJSON(w, 502, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, 200, map[string]any{
		"ok":         true,
		"reply":      answer,
		"provider":   s.LLM.Settings().Provider,
		"chatModel":  s.LLM.Settings().ChatModel,
		"embedReady": s.LLM.EmbedReady(),
		"embedVia":   "third-party-middleware",
	})
}

func (s *Server) handleKBEmbedStatus(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.requireAuth(w, r, "admin", "cs"); !ok {
		return
	}
	if r.Method != http.MethodGet {
		writeJSON(w, 405, map[string]string{"error": "method not allowed"})
		return
	}
	st := s.RAG.EmbedStatus()
	writeJSON(w, 200, st)
}

func (s *Server) handleKBReindex(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.requireAuth(w, r, "admin"); !ok {
		return
	}
	if r.Method != http.MethodPost {
		writeJSON(w, 405, map[string]string{"error": "method not allowed"})
		return
	}
	writeJSON(w, 200, s.RAG.ReindexAll())
}
