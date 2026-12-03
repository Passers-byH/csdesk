package embedmw

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
	"unicode"
)

type Config struct {
	UpstreamBase  string
	UpstreamKey   string
	UpstreamModel string
	Dim           int
	AllowLocal    bool
}

func LoadConfig() Config {
	dim, _ := strconv.Atoi(strings.TrimSpace(os.Getenv("EMBED_DIM")))
	if dim <= 0 {
		dim = 1536
	}
	key := strings.TrimSpace(os.Getenv("EMBED_UPSTREAM_KEY"))
	if key == "" {
		key = strings.TrimSpace(os.Getenv("LLM_API_KEY"))
	}
	base := strings.TrimSpace(os.Getenv("EMBED_UPSTREAM_BASE"))
	if base == "" {
		base = "https://dashscope.aliyuncs.com/compatible-mode/v1"
	}
	model := strings.TrimSpace(os.Getenv("EMBED_UPSTREAM_MODEL"))
	if model == "" {
		model = "text-embedding-v2"
	}
	// Local hashing is opt-in only. Production path is always third-party upstream via this middleware.
	allowLocal := false
	switch strings.ToLower(strings.TrimSpace(os.Getenv("EMBED_ALLOW_LOCAL"))) {
	case "1", "true", "on", "yes":
		allowLocal = true
	}
	return Config{
		UpstreamBase:  strings.TrimRight(base, "/"),
		UpstreamKey:   key,
		UpstreamModel: model,
		Dim:           dim,
		AllowLocal:    allowLocal,
	}
}

func (c Config) ModelName() string {
	if c.UpstreamKey != "" {
		return c.UpstreamModel
	}
	if c.AllowLocal {
		return "local-hashing-v1"
	}
	return c.UpstreamModel
}

func (c Config) Mode() string {
	if c.UpstreamKey != "" {
		return "upstream"
	}
	if c.AllowLocal {
		return "local"
	}
	return "unconfigured"
}

func (c Config) Ready() bool {
	return c.UpstreamKey != "" || c.AllowLocal
}

func FormatVector(v []float32) string {
	if len(v) == 0 {
		return "[]"
	}
	var b strings.Builder
	b.Grow(len(v) * 8)
	b.WriteByte('[')
	for i, x := range v {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(strconv.FormatFloat(float64(x), 'f', -1, 32))
	}
	b.WriteByte(']')
	return b.String()
}

func LocalEmbed(text string, dim int) []float32 {
	vec := make([]float32, dim)
	tokens := tokenize(text)
	if len(tokens) == 0 {
		tokens = []string{"empty"}
	}
	for _, tok := range tokens {
		sum := sha256.Sum256([]byte(tok))
		idx := int(binary.LittleEndian.Uint32(sum[0:4])) % dim
		sign := float32(1)
		if sum[4]%2 != 0 {
			sign = -1
		}
		weight := 1.0 + float32(sum[5])/255.0
		vec[idx] += sign * weight
		runes := []rune(tok)
		if len(runes) >= 2 {
			for i := 0; i < len(runes)-1; i++ {
				bg := string(runes[i : i+2])
				s2 := sha256.Sum256([]byte(bg))
				j := int(binary.LittleEndian.Uint32(s2[0:4])) % dim
				sign2 := float32(1)
				if s2[4]%2 != 0 {
					sign2 = -1
				}
				vec[j] += 0.5 * sign2
			}
		}
	}
	var norm float64
	for _, v := range vec {
		norm += float64(v) * float64(v)
	}
	norm = math.Sqrt(norm)
	if norm == 0 {
		norm = 1
	}
	for i := range vec {
		vec[i] = float32(float64(vec[i]) / norm)
	}
	return vec
}

func tokenize(s string) []string {
	s = strings.ToLower(s)
	var out []string
	var b strings.Builder
	flush := func() {
		if b.Len() == 0 {
			return
		}
		out = append(out, b.String())
		b.Reset()
	}
	for _, r := range s {
		if unicode.Is(unicode.Han, r) {
			flush()
			out = append(out, string(r))
			continue
		}
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' {
			b.WriteRune(r)
			continue
		}
		flush()
	}
	flush()
	return out
}

type upstreamResp struct {
	Data []struct {
		Index     int       `json:"index"`
		Embedding []float32 `json:"embedding"`
	} `json:"data"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error"`
}

func (c Config) EmbedTexts(ctx context.Context, texts []string) ([][]float32, error) {
	if len(texts) == 0 {
		return nil, fmt.Errorf("empty input")
	}
	if c.UpstreamKey == "" {
		if !c.AllowLocal {
			return nil, fmt.Errorf("第三方 Embedding 上游未配置：请在后台填写向量 API Key，或设置 EMBED_UPSTREAM_KEY")
		}
		out := make([][]float32, len(texts))
		for i, t := range texts {
			out[i] = LocalEmbed(t, c.Dim)
		}
		return out, nil
	}

	var input any = texts[0]
	if len(texts) > 1 {
		input = texts
	}
	body, _ := json.Marshal(map[string]any{
		"model": c.UpstreamModel,
		"input": input,
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.UpstreamBase+"/embeddings", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.UpstreamKey)
	client := &http.Client{Timeout: 60 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	var out upstreamResp
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, fmt.Errorf("upstream decode: %w (%s)", err, truncate(string(raw), 200))
	}
	if out.Error != nil && out.Error.Message != "" {
		return nil, fmt.Errorf("upstream: %s", out.Error.Message)
	}
	if resp.StatusCode >= 300 {
		return nil, fmt.Errorf("upstream http %d: %s", resp.StatusCode, truncate(string(raw), 200))
	}
	if len(out.Data) == 0 {
		return nil, fmt.Errorf("upstream empty")
	}
	vecs := make([][]float32, len(texts))
	for _, row := range out.Data {
		if row.Index < 0 || row.Index >= len(vecs) {
			continue
		}
		if len(row.Embedding) != c.Dim {
			return nil, fmt.Errorf("embed dim mismatch got %d want %d", len(row.Embedding), c.Dim)
		}
		vecs[row.Index] = row.Embedding
	}
	for i := range vecs {
		if vecs[i] == nil {
			return nil, fmt.Errorf("missing embedding index %d", i)
		}
	}
	return vecs, nil
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}
