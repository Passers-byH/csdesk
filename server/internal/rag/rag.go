package rag

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/csdesk/im-server/internal/store"
	"github.com/google/uuid"
)

// Engine is a lightweight local RAG store using keyword / BM25-ish scoring.
// When OPENAI_API_KEY is set later, embeddings can replace the scorer without
// changing the Retrieve API.
type Engine struct {
	mu   sync.RWMutex
	docs map[string]*store.KnowledgeDoc
	path string
}

type Hit struct {
	Doc    store.KnowledgeDoc `json:"doc"`
	Score  float64            `json:"score"`
	Snippet string            `json:"snippet"`
}

func NewEngine(dataPath string) *Engine {
	e := &Engine{
		docs: make(map[string]*store.KnowledgeDoc),
		path: dataPath,
	}
	_ = os.MkdirAll(filepath.Dir(dataPath), 0o755)
	if err := e.load(); err != nil || len(e.docs) == 0 {
		e.seed()
		_ = e.persist()
	}
	return e
}

func (e *Engine) seed() {
	now := time.Now().UnixMilli()
	samples := []store.KnowledgeDoc{
		{
			ID: uuid.NewString(), Title: "如何修改登录密码", Category: "account",
			Content: "在「我的-账号安全」中点击修改密码。需要验证原密码与手机验证码。若忘记原密码，可通过绑定手机号重置。重置后原设备需重新登录。",
			Tags: []string{"密码", "账号", "登录"}, UpdatedAt: now, Enabled: true,
		},
		{
			ID: uuid.NewString(), Title: "订单退款规则", Category: "billing",
			Content: "未发货订单可在订单详情申请全额退款，一般 1-3 个工作日原路退回。已发货未签收可拦截退款。签收后 7 日内可申请退货退款，需保持商品完好。虚拟商品与定制商品不支持无理由退款。",
			Tags: []string{"退款", "订单", "账单"}, UpdatedAt: now, Enabled: true,
		},
		{
			ID: uuid.NewString(), Title: "物流查询与时效", Category: "product",
			Content: "下单后可在订单详情查看物流单号。普通快递 48 小时内揽收，偏远地区 3-7 天送达。超时未更新可联系在线客服登记催件。",
			Tags: []string{"物流", "快递", "配送"}, UpdatedAt: now, Enabled: true,
		},
		{
			ID: uuid.NewString(), Title: "会员积分说明", Category: "product",
			Content: "每消费 1 元积 1 分，积分可在积分商城兑换优惠券。积分有效期为获取之日起 12 个月，过期自动清零。退款订单对应积分会扣回。",
			Tags: []string{"积分", "会员", "优惠"}, UpdatedAt: now, Enabled: true,
		},
		{
			ID: uuid.NewString(), Title: "发票开具流程", Category: "billing",
			Content: "在订单详情点击申请发票，填写抬头与税号。电子发票一般 24 小时内发送至邮箱。纸质发票随下一单发出或单独邮寄。一个月内可换开一次。",
			Tags: []string{"发票", "税务", "账单"}, UpdatedAt: now, Enabled: true,
		},
		{
			ID: uuid.NewString(), Title: "App 闪退排查", Category: "technical",
			Content: "请先确认系统版本与 App 版本为最新。清理缓存后重启。若仍闪退，提供机型、系统版本与崩溃时间，技术支持将协助排查。安卓可尝试关闭省电限制。",
			Tags: []string{"闪退", "故障", "技术"}, UpdatedAt: now, Enabled: true,
		},
		{
			ID: uuid.NewString(), Title: "转人工客服说明", Category: "general",
			Content: "智能助手可处理常见问题。若需人工协助，请回复「转人工」或点击转人工按钮。系统会根据问题类型分配账单、产品或技术客服。工作时间 9:00-22:00。",
			Tags: []string{"转人工", "客服", "人工"}, UpdatedAt: now, Enabled: true,
		},
		{
			ID: uuid.NewString(), Title: "优惠券使用规则", Category: "billing",
			Content: "优惠券需在有效期内使用，结算页自动匹配最优券。部分券不可与满减叠加。逾期未使用将自动失效，不支持延期。",
			Tags: []string{"优惠券", "促销", "账单"}, UpdatedAt: now, Enabled: true,
		},
	}
	for i := range samples {
		d := samples[i]
		e.docs[d.ID] = &d
	}
}

func (e *Engine) load() error {
	b, err := os.ReadFile(e.path)
	if err != nil {
		return err
	}
	var docs []store.KnowledgeDoc
	if err := json.Unmarshal(b, &docs); err != nil {
		return err
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	e.docs = make(map[string]*store.KnowledgeDoc, len(docs))
	for i := range docs {
		d := docs[i]
		e.docs[d.ID] = &d
	}
	return nil
}

func (e *Engine) persist() error {
	e.mu.RLock()
	docs := make([]store.KnowledgeDoc, 0, len(e.docs))
	for _, d := range e.docs {
		docs = append(docs, *d)
	}
	e.mu.RUnlock()
	b, err := json.MarshalIndent(docs, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(e.path, b, 0o644)
}

func (e *Engine) List() []store.KnowledgeDoc {
	e.mu.RLock()
	defer e.mu.RUnlock()
	out := make([]store.KnowledgeDoc, 0, len(e.docs))
	for _, d := range e.docs {
		out = append(out, *d)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].UpdatedAt > out[j].UpdatedAt })
	return out
}

func (e *Engine) Get(id string) (*store.KnowledgeDoc, bool) {
	e.mu.RLock()
	defer e.mu.RUnlock()
	d, ok := e.docs[id]
	if !ok {
		return nil, false
	}
	cp := *d
	return &cp, true
}

func (e *Engine) Upsert(doc store.KnowledgeDoc) store.KnowledgeDoc {
	e.mu.Lock()
	defer e.mu.Unlock()
	if doc.ID == "" {
		doc.ID = uuid.NewString()
	}
	doc.UpdatedAt = time.Now().UnixMilli()
	e.docs[doc.ID] = &doc
	_ = e.persistLocked()
	return doc
}

func (e *Engine) Delete(id string) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	if _, ok := e.docs[id]; !ok {
		return false
	}
	delete(e.docs, id)
	_ = e.persistLocked()
	return true
}

func (e *Engine) persistLocked() error {
	docs := make([]store.KnowledgeDoc, 0, len(e.docs))
	for _, d := range e.docs {
		docs = append(docs, *d)
	}
	b, err := json.MarshalIndent(docs, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(e.path, b, 0o644)
}

// Retrieve returns top-k knowledge hits for a query.
func (e *Engine) Retrieve(query string, topK int) []Hit {
	if topK <= 0 {
		topK = 3
	}
	tokens := tokenize(query)
	e.mu.RLock()
	defer e.mu.RUnlock()

	hits := make([]Hit, 0)
	for _, d := range e.docs {
		if !d.Enabled {
			continue
		}
		score := scoreDoc(tokens, d)
		if score <= 0 {
			continue
		}
		hits = append(hits, Hit{
			Doc:     *d,
			Score:   score,
			Snippet: snippet(d.Content, 120),
		})
	}
	sort.Slice(hits, func(i, j int) bool { return hits[i].Score > hits[j].Score })
	if len(hits) > topK {
		hits = hits[:topK]
	}
	return hits
}

func tokenize(s string) []string {
	s = strings.ToLower(s)
	var b strings.Builder
	var out []string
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
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
			continue
		}
		flush()
	}
	flush()
	return out
}

func scoreDoc(tokens []string, d *store.KnowledgeDoc) float64 {
	text := strings.ToLower(d.Title + " " + d.Content + " " + strings.Join(d.Tags, " "))
	var score float64
	for _, t := range tokens {
		if t == "" {
			continue
		}
		count := strings.Count(text, t)
		if count == 0 {
			continue
		}
		w := 1.0
		if len([]rune(t)) == 1 {
			w = 0.35 // single Chinese char weaker
		}
		if strings.Contains(strings.ToLower(d.Title), t) {
			w *= 2.5
		}
		for _, tag := range d.Tags {
			if strings.Contains(strings.ToLower(tag), t) {
				w *= 1.8
			}
		}
		score += float64(count) * w
	}
	return score
}

func snippet(s string, n int) string {
	runes := []rune(s)
	if len(runes) <= n {
		return s
	}
	return string(runes[:n]) + "…"
}

// InferSkill guesses CS skill from query + RAG categories.
func InferSkill(query string, hits []Hit) string {
	q := strings.ToLower(query)
	rules := []struct {
		skill string
		keys  []string
	}{
		{"billing", []string{"退款", "发票", "账单", "支付", "优惠券", "价格", "扣费"}},
		{"technical", []string{"闪退", "报错", "bug", "无法登录", "卡顿", "崩溃", "技术"}},
		{"product", []string{"物流", "快递", "发货", "商品", "积分", "会员", "功能"}},
	}
	for _, r := range rules {
		for _, k := range r.keys {
			if strings.Contains(q, k) {
				return r.skill
			}
		}
	}
	if len(hits) > 0 {
		switch hits[0].Doc.Category {
		case "billing":
			return "billing"
		case "technical":
			return "technical"
		case "product":
			return "product"
		}
	}
	return "general"
}
