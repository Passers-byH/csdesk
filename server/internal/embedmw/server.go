package embedmw

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/csdesk/im-server/internal/redisx"
	"github.com/redis/go-redis/v9"
)

type Server struct {
	resolver *Resolver
	store    *Store
	rdb      *redis.Client
}

func NewServer(resolver *Resolver, store *Store, rdb *redis.Client) *Server {
	return &Server{resolver: resolver, store: store, rdb: rdb}
}

func (s *Server) cfg() Config {
	if s.resolver == nil {
		return Config{Dim: 1536, UpstreamModel: "text-embedding-v2"}
	}
	return s.resolver.Current()
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/health", s.handleHealth)
	mux.HandleFunc("/v1/embeddings", s.handleEmbeddings)
	mux.HandleFunc("/v1/index", s.handleIndex)
	mux.HandleFunc("/v1/index/", s.handleIndexItem)
	mux.HandleFunc("/v1/search", s.handleSearch)
	mux.HandleFunc("/v1/reindex", s.handleReindex)
	return withCORS(mux)
}

func withCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, DELETE, OPTIONS")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()
	cfg := s.cfg()
	total, embedded, _ := s.store.Counts(ctx)
	upstream := cfg.UpstreamBase
	if cfg.UpstreamKey == "" {
		if cfg.AllowLocal {
			upstream = "local"
		} else {
			upstream = "unconfigured"
		}
	}
	writeJSON(w, 200, map[string]any{
		"ok":       true,
		"service":  "embed-middleware",
		"lang":     "go",
		"via":      "third-party-middleware",
		"upstream": upstream,
		"model":    cfg.ModelName(),
		"dim":      cfg.Dim,
		"ready":    cfg.Ready(),
		"mode":     cfg.Mode(),
		"vectors":  map[string]int{"total": total, "embedded": embedded},
	})
}

func (s *Server) handleEmbeddings(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, 405, map[string]string{"error": "method not allowed"})
		return
	}
	var body struct {
		Input any    `json:"input"`
		Model string `json:"model"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, 400, map[string]string{"error": "invalid json"})
		return
	}
	var texts []string
	switch v := body.Input.(type) {
	case string:
		if strings.TrimSpace(v) != "" {
			texts = []string{strings.TrimSpace(v)}
		}
	case []any:
		for _, item := range v {
			if s, ok := item.(string); ok && strings.TrimSpace(s) != "" {
				texts = append(texts, strings.TrimSpace(s))
			}
		}
	}
	if len(texts) == 0 {
		writeJSON(w, 400, map[string]string{"error": "empty input"})
		return
	}
	cfg := s.cfg()
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	vecs, err := cfg.EmbedTexts(ctx, texts)
	if err != nil {
		writeJSON(w, 502, map[string]string{"error": err.Error()})
		return
	}
	data := make([]map[string]any, 0, len(vecs))
	for i, vec := range vecs {
		data = append(data, map[string]any{
			"object":    "embedding",
			"index":     i,
			"embedding": vec,
		})
	}
	model := body.Model
	if model == "" {
		model = cfg.ModelName()
	}
	writeJSON(w, 200, map[string]any{
		"object": "list",
		"model":  model,
		"data":   data,
	})
}

func (s *Server) handleIndex(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, 405, map[string]string{"error": "method not allowed"})
		return
	}
	var doc Doc
	if err := json.NewDecoder(r.Body).Decode(&doc); err != nil || strings.TrimSpace(doc.ID) == "" {
		writeJSON(w, 400, map[string]string{"error": "doc_id required"})
		return
	}
	cfg := s.cfg()
	if err := s.indexDoc(r.Context(), cfg, doc); err != nil {
		writeJSON(w, 502, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, 200, map[string]any{
		"ok": true, "doc_id": doc.ID, "model": cfg.ModelName(), "dim": cfg.Dim,
	})
}

func (s *Server) handleIndexItem(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimPrefix(r.URL.Path, "/v1/index/")
	id = strings.Trim(id, "/")
	if id == "" {
		writeJSON(w, 404, map[string]string{"error": "not found"})
		return
	}
	if r.Method != http.MethodDelete {
		writeJSON(w, 405, map[string]string{"error": "method not allowed"})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	if err := s.store.Delete(ctx, id); err != nil {
		writeJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true, "doc_id": id})
}

func (s *Server) handleSearch(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, 405, map[string]string{"error": "method not allowed"})
		return
	}
	var body struct {
		Query      string `json:"query"`
		TopK       int    `json:"top_k"`
		PublicOnly bool   `json:"public_only"`
		GroupID    string `json:"group_id"`
		AllowAdmin bool   `json:"allow_admin"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, 400, map[string]string{"error": "invalid json"})
		return
	}
	cfg := s.cfg()
	q := strings.TrimSpace(body.Query)
	if q == "" {
		writeJSON(w, 200, map[string]any{"hits": []Hit{}, "model": cfg.ModelName()})
		return
	}
	topK := body.TopK
	if topK <= 0 {
		topK = 5
	}
	if topK > 20 {
		topK = 20
	}
	ctx, cancel := context.WithTimeout(r.Context(), 45*time.Second)
	defer cancel()
	vecs, err := cfg.EmbedTexts(ctx, []string{q})
	if err != nil {
		writeJSON(w, 502, map[string]string{"error": err.Error()})
		return
	}
	hits, err := s.store.Search(ctx, vecs[0], topK, SearchFilter{
		PublicOnly: body.PublicOnly,
		GroupID:    body.GroupID,
		AllowAdmin: body.AllowAdmin,
	})
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, 200, map[string]any{"hits": hits, "model": cfg.ModelName()})
}

func (s *Server) handleReindex(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, 405, map[string]string{"error": "method not allowed"})
		return
	}
	if s.resolver != nil {
		s.resolver.Invalidate()
	}
	writeJSON(w, 200, s.reindex(r.Context()))
}

func (s *Server) indexDoc(ctx context.Context, cfg Config, doc Doc) error {
	parts := []string{}
	if strings.TrimSpace(doc.Title) != "" {
		parts = append(parts, doc.Title)
	}
	if strings.TrimSpace(doc.Content) != "" {
		parts = append(parts, doc.Content)
	}
	if len(doc.Tags) > 0 {
		parts = append(parts, strings.Join(doc.Tags, " "))
	}
	text := strings.Join(parts, "\n")
	vecs, err := cfg.EmbedTexts(ctx, []string{text})
	if err != nil {
		return err
	}
	return s.store.Index(ctx, doc, vecs[0], cfg.ModelName())
}

func (s *Server) reindex(ctx context.Context) map[string]any {
	cfg := s.cfg()
	docs, err := s.store.ListEnabledDocs(ctx)
	if err != nil {
		return map[string]any{"ok": 0, "failed": 0, "errors": []string{err.Error()}}
	}
	ok, failed := 0, 0
	var errors []string
	for _, d := range docs {
		if err := s.indexDoc(ctx, cfg, d); err != nil {
			failed++
			if len(errors) < 8 {
				title := d.Title
				if title == "" {
					title = d.ID
				}
				errors = append(errors, title+": "+err.Error())
			}
			continue
		}
		ok++
	}
	if errors == nil {
		errors = []string{}
	}
	return map[string]any{"ok": ok, "failed": failed, "errors": errors}
}

func (s *Server) StartRedisWorker(ctx context.Context) {
	if s.rdb == nil {
		return
	}
	log.Printf("embed-middleware redis worker listening on %s", redisx.KeyEmbedJobs)
	go func() {
		for {
			select {
			case <-ctx.Done():
				return
			default:
			}
			res, err := s.rdb.BRPop(ctx, 5*time.Second, redisx.KeyEmbedJobs).Result()
			if err == redis.Nil {
				continue
			}
			if err != nil {
				if ctx.Err() != nil {
					return
				}
				log.Printf("embed redis pop: %v", err)
				time.Sleep(time.Second)
				continue
			}
			if len(res) < 2 {
				continue
			}
			var job map[string]any
			if err := json.Unmarshal([]byte(res[1]), &job); err != nil {
				continue
			}
			action, _ := job["action"].(string)
			switch action {
			case "reload":
				if s.resolver != nil {
					s.resolver.Invalidate()
				}
			case "reindex":
				if s.resolver != nil {
					s.resolver.Invalidate()
				}
				_ = s.reindex(context.Background())
			case "index":
				raw, _ := json.Marshal(job["doc"])
				var doc Doc
				if json.Unmarshal(raw, &doc) == nil && doc.ID != "" {
					_ = s.indexDoc(context.Background(), s.cfg(), doc)
				}
			case "delete":
				if id, ok := job["doc_id"].(string); ok && id != "" {
					_ = s.store.Delete(context.Background(), id)
				}
			}
		}
	}()
}
