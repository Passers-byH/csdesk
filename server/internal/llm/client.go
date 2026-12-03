package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

type Client struct {
	settings *SettingsStore
	http     *http.Client
}

func NewClient(settings *SettingsStore) *Client {
	return &Client{
		settings: settings,
		http:     &http.Client{Timeout: 45 * time.Second},
	}
}

func (c *Client) Ready() bool {
	st := c.settings.GetSecret()
	return st.Enabled && strings.TrimSpace(st.APIKey) != "" && strings.TrimSpace(st.APIBase) != ""
}

func (c *Client) EmbedReady() bool {
	if !c.Ready() {
		return false
	}
	st := c.settings.GetSecret()
	base, key := embedEndpoint(st)
	return base != "" && key != "" && strings.TrimSpace(st.EmbedModel) != ""
}

func (c *Client) Settings() Settings {
	return c.settings.GetSecret()
}

func embedEndpoint(st Settings) (base, key string) {
	base = strings.TrimSpace(st.EmbedAPIBase)
	if base == "" {
		base = strings.TrimSpace(st.APIBase)
	}
	key = strings.TrimSpace(st.EmbedAPIKey)
	if key == "" {
		key = strings.TrimSpace(st.APIKey)
	}
	// DeepSeek chat endpoint cannot do embeddings.
	if strings.Contains(base, "deepseek.com") {
		return "", ""
	}
	return base, key
}

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type chatRequest struct {
	Model       string        `json:"model"`
	Messages    []chatMessage `json:"messages"`
	Temperature float64       `json:"temperature"`
}

type chatResponse struct {
	Choices []struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	} `json:"choices"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error"`
}

func (c *Client) Chat(ctx context.Context, system, user string) (string, error) {
	st := c.settings.GetSecret()
	if !st.Enabled || st.APIKey == "" {
		return "", fmt.Errorf("llm not configured")
	}
	body, _ := json.Marshal(chatRequest{
		Model: st.ChatModel,
		Messages: []chatMessage{
			{Role: "system", Content: system},
			{Role: "user", Content: user},
		},
		Temperature: st.Temperature,
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, st.APIBase+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+st.APIKey)
	resp, err := c.http.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	var out chatResponse
	if err := json.Unmarshal(raw, &out); err != nil {
		return "", fmt.Errorf("llm decode: %w (%s)", err, truncate(string(raw), 200))
	}
	if out.Error != nil && out.Error.Message != "" {
		return "", fmt.Errorf("llm: %s", out.Error.Message)
	}
	if resp.StatusCode >= 300 {
		return "", fmt.Errorf("llm http %d: %s", resp.StatusCode, truncate(string(raw), 200))
	}
	if len(out.Choices) == 0 {
		return "", fmt.Errorf("llm empty response")
	}
	return strings.TrimSpace(out.Choices[0].Message.Content), nil
}

type embedRequest struct {
	Model string `json:"model"`
	Input string `json:"input"`
}

type embedResponse struct {
	Data []struct {
		Embedding []float32 `json:"embedding"`
	} `json:"data"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error"`
}

func (c *Client) Embed(ctx context.Context, text string) ([]float32, error) {
	st := c.settings.GetSecret()
	if !st.Enabled {
		return nil, fmt.Errorf("llm not configured")
	}
	base, key := embedEndpoint(st)
	if base == "" || key == "" {
		return nil, fmt.Errorf("embedding endpoint not configured (DeepSeek 对话需另配千问向量接口)")
	}
	text = strings.TrimSpace(text)
	if text == "" {
		return nil, fmt.Errorf("empty text")
	}
	if len([]rune(text)) > 6000 {
		r := []rune(text)
		text = string(r[:6000])
	}
	body, _ := json.Marshal(embedRequest{Model: st.EmbedModel, Input: text})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/embeddings", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+key)
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	var out embedResponse
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, fmt.Errorf("embed decode: %w (%s)", err, truncate(string(raw), 200))
	}
	if out.Error != nil && out.Error.Message != "" {
		return nil, fmt.Errorf("embed: %s", out.Error.Message)
	}
	if resp.StatusCode >= 300 {
		return nil, fmt.Errorf("embed http %d: %s", resp.StatusCode, truncate(string(raw), 200))
	}
	if len(out.Data) == 0 || len(out.Data[0].Embedding) == 0 {
		return nil, fmt.Errorf("embed empty response")
	}
	vec := out.Data[0].Embedding
	if st.EmbedDim > 0 && len(vec) != st.EmbedDim {
		return nil, fmt.Errorf("embed dim mismatch: got %d want %d（千问请用 text-embedding-v2 / 1536 维）", len(vec), st.EmbedDim)
	}
	return vec, nil
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}
