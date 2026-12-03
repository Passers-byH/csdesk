package rag

import (
	"context"
	"log"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/csdesk/im-server/internal/llm"
	"github.com/csdesk/im-server/internal/store"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Engine stores knowledge docs in PostgreSQL and keeps an in-memory
// snapshot for low-latency keyword retrieval. Vector search hits Postgres.
type Engine struct {
	mu     sync.RWMutex
	docs   map[string]*store.KnowledgeDoc
	pool   *pgxpool.Pool
	client *llm.Client
}

type Hit struct {
	Doc     store.KnowledgeDoc `json:"doc"`
	Score   float64            `json:"score"`
	Snippet string             `json:"snippet"`
	Source  string             `json:"source,omitempty"` // keyword | vector | hybrid
}

type EmbedStatus struct {
	Total     int  `json:"total"`
	Embedded  int  `json:"embedded"`
	Pending   int  `json:"pending"`
	LLMReady  bool `json:"llmReady"`
}

func NewEngine(pool *pgxpool.Pool, client *llm.Client) *Engine {
	e := &Engine{
		docs:   make(map[string]*store.KnowledgeDoc),
		pool:   pool,
		client: client,
	}
	if err := e.reload(); err != nil {
		log.Printf("rag reload: %v", err)
	}
	if len(e.docs) == 0 {
		if err := e.seed(); err != nil {
			log.Printf("rag seed: %v", err)
		}
	}
	return e
}

func (e *Engine) SetClient(c *llm.Client) {
	e.client = c
}

func (e *Engine) ctx() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), 8*time.Second)
}

func (e *Engine) seed() error {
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
	for _, d := range samples {
		if err := e.persistDoc(d); err != nil {
			return err
		}
	}
	return e.reload()
}

func (e *Engine) reload() error {
	ctx, cancel := e.ctx()
	defer cancel()
	rows, err := e.pool.Query(ctx, `
		SELECT id, title, category, content, tags, updated_at, enabled
		FROM knowledge_docs
	`)
	if err != nil {
		return err
	}
	defer rows.Close()
	next := make(map[string]*store.KnowledgeDoc)
	for rows.Next() {
		var d store.KnowledgeDoc
		var tags []string
		if err := rows.Scan(&d.ID, &d.Title, &d.Category, &d.Content, &tags, &d.UpdatedAt, &d.Enabled); err != nil {
			continue
		}
		if tags == nil {
			tags = []string{}
		}
		d.Tags = tags
		cp := d
		next[d.ID] = &cp
	}
	e.mu.Lock()
	e.docs = next
	e.mu.Unlock()
	return nil
}

func (e *Engine) persistDoc(doc store.KnowledgeDoc) error {
	ctx, cancel := e.ctx()
	defer cancel()
	if doc.Tags == nil {
		doc.Tags = []string{}
	}
	_, err := e.pool.Exec(ctx, `
		INSERT INTO knowledge_docs (id, title, category, content, tags, updated_at, enabled)
		VALUES ($1,$2,$3,$4,$5,$6,$7)
		ON CONFLICT (id) DO UPDATE SET
			title=EXCLUDED.title,
			category=EXCLUDED.category,
			content=EXCLUDED.content,
			tags=EXCLUDED.tags,
			updated_at=EXCLUDED.updated_at,
			enabled=EXCLUDED.enabled,
			embedding=NULL,
			embedding_model='',
			embedded_at=0
	`, doc.ID, doc.Title, doc.Category, doc.Content, doc.Tags, doc.UpdatedAt, doc.Enabled)
	return err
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
	if doc.ID == "" {
		doc.ID = uuid.NewString()
	}
	doc.UpdatedAt = time.Now().UnixMilli()
	if doc.Tags == nil {
		doc.Tags = []string{}
	}
	if err := e.persistDoc(doc); err != nil {
		log.Printf("rag upsert: %v", err)
	}
	e.mu.Lock()
	cp := doc
	e.docs[doc.ID] = &cp
	e.mu.Unlock()

	if e.client != nil && e.client.EmbedReady() {
		if err := e.embedDoc(doc); err != nil {
			log.Printf("rag embed %s: %v", doc.ID, err)
		}
	}
	return doc
}

func (e *Engine) Delete(id string) bool {
	ctx, cancel := e.ctx()
	defer cancel()
	tag, err := e.pool.Exec(ctx, `DELETE FROM knowledge_docs WHERE id=$1`, id)
	if err != nil || tag.RowsAffected() == 0 {
		return false
	}
	e.mu.Lock()
	delete(e.docs, id)
	e.mu.Unlock()
	return true
}

func (e *Engine) embedText(doc store.KnowledgeDoc) string {
	parts := []string{doc.Title, doc.Content}
	if len(doc.Tags) > 0 {
		parts = append(parts, strings.Join(doc.Tags, " "))
	}
	return strings.Join(parts, "\n")
}

func (e *Engine) embedDoc(doc store.KnowledgeDoc) error {
	if e.client == nil || !e.client.EmbedReady() {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	vec, err := e.client.Embed(ctx, e.embedText(doc))
	if err != nil {
		return err
	}
	model := e.client.Settings().EmbedModel
	now := time.Now().UnixMilli()
	writeCtx, writeCancel := e.ctx()
	defer writeCancel()
	_, err = e.pool.Exec(writeCtx, `
		UPDATE knowledge_docs
		SET embedding=$2::vector, embedding_model=$3, embedded_at=$4
		WHERE id=$1
	`, doc.ID, llm.FormatVector(vec), model, now)
	return err
}

func (e *Engine) EmbedStatus() EmbedStatus {
	ctx, cancel := e.ctx()
	defer cancel()
	var total, embedded int
	_ = e.pool.QueryRow(ctx, `
		SELECT COUNT(*), COUNT(*) FILTER (WHERE embedding IS NOT NULL)
		FROM knowledge_docs
	`).Scan(&total, &embedded)
	return EmbedStatus{
		Total:    total,
		Embedded: embedded,
		Pending:  total - embedded,
		LLMReady: e.client != nil && e.client.EmbedReady(),
	}
}

type ReindexResult struct {
	OK      int      `json:"ok"`
	Failed  int      `json:"failed"`
	Errors  []string `json:"errors,omitempty"`
	Status  EmbedStatus `json:"status"`
}

func (e *Engine) ReindexAll() ReindexResult {
	res := ReindexResult{Errors: []string{}}
	if e.client == nil || !e.client.EmbedReady() {
		res.Errors = append(res.Errors, "向量接口未就绪：请使用通义千问 Embedding，或为 DeepSeek 配置千问向量 API")
		res.Status = e.EmbedStatus()
		return res
	}
	docs := e.List()
	for _, d := range docs {
		if err := e.embedDoc(d); err != nil {
			res.Failed++
			if len(res.Errors) < 8 {
				res.Errors = append(res.Errors, d.Title+": "+err.Error())
			}
			continue
		}
		res.OK++
	}
	res.Status = e.EmbedStatus()
	return res
}

func (e *Engine) Retrieve(query string, topK int) []Hit {
	if topK <= 0 {
		topK = 3
	}
	kw := e.retrieveKeyword(query, topK*2)
	vec := e.retrieveVector(query, topK*2)
	return mergeHits(kw, vec, topK)
}

func (e *Engine) retrieveKeyword(query string, topK int) []Hit {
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
			Source:  "keyword",
		})
	}
	sort.Slice(hits, func(i, j int) bool { return hits[i].Score > hits[j].Score })
	if len(hits) > topK {
		hits = hits[:topK]
	}
	return hits
}

func (e *Engine) retrieveVector(query string, topK int) []Hit {
	if e.client == nil || !e.client.EmbedReady() {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	emb, err := e.client.Embed(ctx, query)
	if err != nil {
		log.Printf("rag query embed: %v", err)
		return nil
	}
	qCtx, qCancel := e.ctx()
	defer qCancel()
	rows, err := e.pool.Query(qCtx, `
		SELECT id, title, category, content, tags, updated_at, enabled,
		       1 - (embedding <=> $1::vector) AS score
		FROM knowledge_docs
		WHERE enabled = TRUE AND embedding IS NOT NULL
		ORDER BY embedding <=> $1::vector
		LIMIT $2
	`, llm.FormatVector(emb), topK)
	if err != nil {
		log.Printf("rag vector search: %v", err)
		return nil
	}
	defer rows.Close()
	hits := make([]Hit, 0)
	for rows.Next() {
		var d store.KnowledgeDoc
		var tags []string
		var score float64
		if err := rows.Scan(&d.ID, &d.Title, &d.Category, &d.Content, &tags, &d.UpdatedAt, &d.Enabled, &score); err != nil {
			continue
		}
		if tags == nil {
			tags = []string{}
		}
		d.Tags = tags
		// Cosine similarity ~0.2+ often useful; scale to keyword-ish range.
		scaled := score * 4.0
		if scaled < 0.6 {
			continue
		}
		hits = append(hits, Hit{
			Doc:     d,
			Score:   scaled,
			Snippet: snippet(d.Content, 120),
			Source:  "vector",
		})
	}
	return hits
}

func mergeHits(keyword, vector []Hit, topK int) []Hit {
	byID := map[string]Hit{}
	for _, h := range keyword {
		byID[h.Doc.ID] = h
	}
	for _, h := range vector {
		if prev, ok := byID[h.Doc.ID]; ok {
			score := prev.Score
			if h.Score > score {
				score = h.Score
			}
			// boost overlap
			score = score*0.7 + (prev.Score+h.Score)*0.2
			h.Score = score
			h.Source = "hybrid"
			byID[h.Doc.ID] = h
			continue
		}
		byID[h.Doc.ID] = h
	}
	out := make([]Hit, 0, len(byID))
	for _, h := range byID {
		out = append(out, h)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Score > out[j].Score })
	if len(out) > topK {
		out = out[:topK]
	}
	return out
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
			w = 0.35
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
