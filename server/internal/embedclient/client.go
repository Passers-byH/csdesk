package embedclient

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

	"github.com/csdesk/im-server/internal/store"
)

type Client struct {
	base string
	http *http.Client
}

type Hit struct {
	DocID      string   `json:"doc_id"`
	Title      string   `json:"title"`
	Category   string   `json:"category"`
	Content    string   `json:"content"`
	Tags       []string `json:"tags"`
	Score      float64  `json:"score"`
	Visibility string   `json:"visibility"`
	GroupID    string   `json:"group_id"`
}

type SearchFilter struct {
	PublicOnly bool
	GroupID    string
	AllowAdmin bool
}

type Health struct {
	OK       bool   `json:"ok"`
	Ready    bool   `json:"ready"`
	Mode     string `json:"mode"`
	Model    string `json:"model"`
	Upstream string `json:"upstream"`
	Via      string `json:"via"`
	Dim      int    `json:"dim"`
}

func New() *Client {
	base := strings.TrimSpace(os.Getenv("EMBED_MIDDLEWARE_URL"))
	if base == "" {
		base = "http://127.0.0.1:3861"
	}
	return &Client{
		base: strings.TrimRight(base, "/"),
		http: &http.Client{Timeout: 45 * time.Second},
	}
}

func (c *Client) BaseURL() string { return c.base }

func (c *Client) Health(ctx context.Context) (Health, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.base+"/health", nil)
	if err != nil {
		return Health{}, err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return Health{}, err
	}
	defer resp.Body.Close()
	var body Health
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return Health{}, err
	}
	if resp.StatusCode >= 300 {
		return body, fmt.Errorf("embed health http %d", resp.StatusCode)
	}
	return body, nil
}

func (c *Client) Ready(ctx context.Context) bool {
	h, err := c.Health(ctx)
	return err == nil && h.OK && h.Ready
}

func (c *Client) Search(ctx context.Context, query string, topK int, filter SearchFilter) ([]Hit, error) {
	payload, _ := json.Marshal(map[string]any{
		"query":       query,
		"top_k":       topK,
		"public_only": filter.PublicOnly,
		"group_id":    filter.GroupID,
		"allow_admin": filter.AllowAdmin,
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base+"/v1/search", bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 300 {
		return nil, fmt.Errorf("embed search http %d: %s", resp.StatusCode, truncate(string(raw), 200))
	}
	var out struct {
		Hits []Hit `json:"hits"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, err
	}
	return out.Hits, nil
}

func (c *Client) Index(ctx context.Context, doc store.KnowledgeDoc) error {
	vis := store.NormalizeKBVisibility(doc.Visibility)
	groupID := ""
	if vis == "private" {
		groupID = store.NormalizeGroupID(doc.GroupID)
	}
	payload, _ := json.Marshal(map[string]any{
		"doc_id":     doc.ID,
		"title":      doc.Title,
		"category":   doc.Category,
		"content":    doc.Content,
		"tags":       doc.Tags,
		"visibility": vis,
		"group_id":   groupID,
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base+"/v1/index", bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 300 {
		return fmt.Errorf("embed index http %d: %s", resp.StatusCode, truncate(string(raw), 200))
	}
	return nil
}

func (c *Client) Delete(ctx context.Context, docID string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodDelete, c.base+"/v1/index/"+docID, nil)
	if err != nil {
		return err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		raw, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("embed delete http %d: %s", resp.StatusCode, truncate(string(raw), 200))
	}
	return nil
}

func (c *Client) Reindex(ctx context.Context) (map[string]any, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base+"/v1/reindex", bytes.NewReader([]byte("{}")))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 300 {
		return nil, fmt.Errorf("embed reindex http %d: %s", resp.StatusCode, truncate(string(raw), 200))
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}
