package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
)

type Client struct {
	settings *SettingsStore
	http     *http.Client
	embedURL string
}

func NewClient(settings *SettingsStore) *Client {
	base := strings.TrimSpace(os.Getenv("EMBED_MIDDLEWARE_URL"))
	if base == "" {
		base = "http://127.0.0.1:3861"
	}
	return &Client{
		settings: settings,
		http:     &http.Client{Timeout: 45 * time.Second},
		embedURL: strings.TrimRight(base, "/"),
	}
}

func (c *Client) Ready() bool {
	st := c.settings.GetSecret()
	return st.Enabled && strings.TrimSpace(st.APIKey) != "" && strings.TrimSpace(st.APIBase) != ""
}

// EmbedReady reports whether the third-party embed middleware can serve vectors.
// Chat provider (Qwen / DeepSeek / custom) never talks to embedding APIs directly.
func (c *Client) EmbedReady() bool {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.embedURL+"/health", nil)
	if err != nil {
		return false
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	var body struct {
		OK    bool `json:"ok"`
		Ready bool `json:"ready"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&body)
	return resp.StatusCode < 300 && body.OK && body.Ready
}

func (c *Client) Settings() Settings {
	return c.settings.GetSecret()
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

type embedResponse struct {
	Data []struct {
		Embedding []float32 `json:"embedding"`
	} `json:"data"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error,omitempty"`
}

// Embed always goes through the third-party embed-middleware, never the chat provider.
func (c *Client) Embed(ctx context.Context, text string) ([]float32, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return nil, fmt.Errorf("empty text")
	}
	if len([]rune(text)) > 6000 {
		r := []rune(text)
		text = string(r[:6000])
	}
	body, _ := json.Marshal(map[string]any{"input": text})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.embedURL+"/v1/embeddings", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("embed middleware: %w", err)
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
		var errBody struct {
			Error string `json:"error"`
		}
		_ = json.Unmarshal(raw, &errBody)
		if errBody.Error != "" {
			return nil, fmt.Errorf("embed middleware: %s", errBody.Error)
		}
		return nil, fmt.Errorf("embed middleware http %d: %s", resp.StatusCode, truncate(string(raw), 200))
	}
	if len(out.Data) == 0 || len(out.Data[0].Embedding) == 0 {
		return nil, fmt.Errorf("embed empty response")
	}
	return out.Data[0].Embedding, nil
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}
