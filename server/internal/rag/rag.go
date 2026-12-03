package rag

import (
	"context"
	"log"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/csdesk/im-server/internal/embedclient"
	"github.com/csdesk/im-server/internal/store"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Engine stores knowledge docs in PostgreSQL and keeps an in-memory
// snapshot for low-latency keyword retrieval. Vector search goes through
// the embed-middleware (pgvector).
type Engine struct {
	mu     sync.RWMutex
	docs   map[string]*store.KnowledgeDoc
	pool   *pgxpool.Pool
	embed  *embedclient.Client
}

type Hit struct {
	Doc     store.KnowledgeDoc `json:"doc"`
	Score   float64            `json:"score"`
	Snippet string             `json:"snippet"`
	Source  string             `json:"source,omitempty"` // keyword | vector | hybrid
}

type EmbedStatus struct {
	Total     int    `json:"total"`
	Embedded  int    `json:"embedded"`
	Pending   int    `json:"pending"`
	LLMReady  bool   `json:"llmReady"` // middleware ready (kept for UI compatibility)
	Ready     bool   `json:"ready"`
	Mode      string `json:"mode"`
	Model     string `json:"model"`
	Upstream  string `json:"upstream"`
	Via       string `json:"via"`
	BaseURL   string `json:"baseUrl"`
}

func NewEngine(pool *pgxpool.Pool, embed *embedclient.Client) *Engine {
	if embed == nil {
		embed = embedclient.New()
	}
	e := &Engine{
		docs:  make(map[string]*store.KnowledgeDoc),
		pool:  pool,
		embed: embed,
	}
	if err := e.reload(); err != nil {
		log.Printf("rag reload: %v", err)
	}
	if len(e.docs) == 0 {
		if err := e.seed(); err != nil {
			log.Printf("rag seed: %v", err)
		}
	}
	e.ensurePrivateSamples()
	return e
}

func (e *Engine) SetEmbed(c *embedclient.Client) {
	e.embed = c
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
			Tags: []string{"密码", "账号", "登录"}, UpdatedAt: now, Enabled: true, Visibility: "public",
		},
		{
			ID: uuid.NewString(), Title: "订单退款规则", Category: "billing",
			Content: "未发货订单可在订单详情申请全额退款，一般 1-3 个工作日原路退回。已发货未签收可拦截退款。签收后 7 日内可申请退货退款，需保持商品完好。虚拟商品与定制商品不支持无理由退款。",
			Tags: []string{"退款", "订单", "账单"}, UpdatedAt: now, Enabled: true, Visibility: "public",
		},
		{
			ID: uuid.NewString(), Title: "物流查询与时效", Category: "product",
			Content: "下单后可在订单详情查看物流单号。普通快递 48 小时内揽收，偏远地区 3-7 天送达。超时未更新可联系在线客服登记催件。",
			Tags: []string{"物流", "快递", "配送"}, UpdatedAt: now, Enabled: true, Visibility: "public",
		},
		{
			ID: uuid.NewString(), Title: "会员积分说明", Category: "product",
			Content: "每消费 1 元积 1 分，积分可在积分商城兑换优惠券。积分有效期为获取之日起 12 个月，过期自动清零。退款订单对应积分会扣回。",
			Tags: []string{"积分", "会员", "优惠"}, UpdatedAt: now, Enabled: true, Visibility: "public",
		},
		{
			ID: uuid.NewString(), Title: "发票开具流程", Category: "billing",
			Content: "在订单详情点击申请发票，填写抬头与税号。电子发票一般 24 小时内发送至邮箱。纸质发票随下一单发出或单独邮寄。一个月内可换开一次。",
			Tags: []string{"发票", "税务", "账单"}, UpdatedAt: now, Enabled: true, Visibility: "public",
		},
		{
			ID: uuid.NewString(), Title: "App 闪退排查", Category: "technical",
			Content: "请先确认系统版本与 App 版本为最新。清理缓存后重启。若仍闪退，提供机型、系统版本与崩溃时间，技术支持将协助排查。安卓可尝试关闭省电限制。",
			Tags: []string{"闪退", "故障", "技术"}, UpdatedAt: now, Enabled: true, Visibility: "public",
		},
		{
			ID: uuid.NewString(), Title: "转人工客服说明", Category: "general",
			Content: "智能助手可处理常见问题。若需人工协助，请回复「转人工」或点击转人工按钮。系统会根据问题类型分配账单、产品或技术客服。工作时间 9:00-22:00。",
			Tags: []string{"转人工", "客服", "人工"}, UpdatedAt: now, Enabled: true, Visibility: "public",
		},
		{
			ID: uuid.NewString(), Title: "优惠券使用规则", Category: "billing",
			Content: "优惠券需在有效期内使用，结算页自动匹配最优券。部分券不可与满减叠加。逾期未使用将自动失效，不支持延期。",
			Tags: []string{"优惠券", "促销", "账单"}, UpdatedAt: now, Enabled: true, Visibility: "public",
		},
	}
	for _, d := range samples {
		if err := e.persistDoc(d); err != nil {
			return err
		}
	}
	return e.reload()
}

func (e *Engine) ensurePrivateSamples() {
	now := time.Now().UnixMilli()
	samples := []store.KnowledgeDoc{
		{
			ID: "kb-private-billing-refund", Title: "账单组内部退款核对口径", Category: "billing",
			Content: "账单组私有口径：大额退款需先核对支付渠道流水号，再由组长审批。本组外坐席不得引用本条。",
			Tags: []string{"退款", "内部", "账单组"}, UpdatedAt: now, Enabled: true,
			Visibility: "private", GroupID: "billing",
		},
		{
			ID: "kb-private-tech-crash", Title: "技术组内部崩溃日志路径", Category: "technical",
			Content: "技术组私有资料：安卓崩溃日志默认路径 /sdcard/Android/data/.../crash，iOS 需引导用户导出 sysdiagnose。本组外坐席不得引用本条。",
			Tags: []string{"闪退", "日志", "技术组"}, UpdatedAt: now, Enabled: true,
			Visibility: "private", GroupID: "technical",
		},
	}
	for _, d := range samples {
		if _, ok := e.Get(d.ID); ok {
			continue
		}
		e.Upsert(d)
	}
}

func (e *Engine) reload() error {
	ctx, cancel := e.ctx()
	defer cancel()
	rows, err := e.pool.Query(ctx, `
		SELECT id, title, category, content, tags, updated_at, enabled,
		       COALESCE(NULLIF(visibility,''), 'public'), COALESCE(group_id, '')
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
		if err := rows.Scan(&d.ID, &d.Title, &d.Category, &d.Content, &tags, &d.UpdatedAt, &d.Enabled, &d.Visibility, &d.GroupID); err != nil {
			continue
		}
		if tags == nil {
			tags = []string{}
		}
		d.Tags = tags
		d.Visibility = store.NormalizeKBVisibility(d.Visibility)
		if d.Visibility == "private" {
			d.GroupID = store.NormalizeGroupID(d.GroupID)
		} else {
			d.GroupID = ""
		}
		cp := d
		next[d.ID] = &cp
	}
	e.mu.Lock()
	e.docs = next
	e.mu.Unlock()
	return nil
}

func normalizeDoc(doc store.KnowledgeDoc) store.KnowledgeDoc {
	if doc.Tags == nil {
		doc.Tags = []string{}
	}
	doc.Visibility = store.NormalizeKBVisibility(doc.Visibility)
	if doc.Visibility == "private" {
		doc.GroupID = store.NormalizeGroupID(doc.GroupID)
	} else {
		doc.GroupID = ""
	}
	return doc
}

func (e *Engine) persistDoc(doc store.KnowledgeDoc) error {
	ctx, cancel := e.ctx()
	defer cancel()
	doc = normalizeDoc(doc)
	_, err := e.pool.Exec(ctx, `
		INSERT INTO knowledge_docs (id, title, category, content, tags, updated_at, enabled, visibility, group_id)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)
		ON CONFLICT (id) DO UPDATE SET
			title=EXCLUDED.title,
			category=EXCLUDED.category,
			content=EXCLUDED.content,
			tags=EXCLUDED.tags,
			updated_at=EXCLUDED.updated_at,
			enabled=EXCLUDED.enabled,
			visibility=EXCLUDED.visibility,
			group_id=EXCLUDED.group_id,
			embedding=NULL,
			embedding_model='',
			embedded_at=0
	`, doc.ID, doc.Title, doc.Category, doc.Content, doc.Tags, doc.UpdatedAt, doc.Enabled, doc.Visibility, doc.GroupID)
	return err
}

// Access controls which knowledge docs may be listed or retrieved.
type Access struct {
	GroupID    string // viewer's CS group
	AllowAdmin bool   // admin sees/manages all private docs
	PublicOnly bool   // AI triage: only public knowledge
}

func (e *Engine) List() []store.KnowledgeDoc {
	return e.ListFor(Access{AllowAdmin: true})
}

func (e *Engine) ListFor(access Access) []store.KnowledgeDoc {
	e.mu.RLock()
	defer e.mu.RUnlock()
	out := make([]store.KnowledgeDoc, 0, len(e.docs))
	for _, d := range e.docs {
		if !docAllowed(*d, access) {
			continue
		}
		out = append(out, *d)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].UpdatedAt > out[j].UpdatedAt })
	return out
}

func docAllowed(doc store.KnowledgeDoc, access Access) bool {
	if access.PublicOnly {
		return store.NormalizeKBVisibility(doc.Visibility) == "public"
	}
	return store.KBVisibleTo(doc, access.GroupID, access.AllowAdmin)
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
	doc = normalizeDoc(doc)
	if err := e.persistDoc(doc); err != nil {
		log.Printf("rag upsert: %v", err)
	}
	e.mu.Lock()
	cp := doc
	e.docs[doc.ID] = &cp
	e.mu.Unlock()

	if e.embed != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
		defer cancel()
		if err := e.embed.Index(ctx, doc); err != nil {
			log.Printf("rag embed middleware index %s: %v", doc.ID, err)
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
	if e.embed != nil {
		dctx, dcancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer dcancel()
		_ = e.embed.Delete(dctx, id)
	}
	return true
}

func (e *Engine) EmbedStatus() EmbedStatus {
	ctx, cancel := e.ctx()
	defer cancel()
	var total, embedded int
	_ = e.pool.QueryRow(ctx, `
		SELECT
			(SELECT COUNT(*) FROM knowledge_docs),
			(SELECT COUNT(*) FROM kb_vectors WHERE embedding IS NOT NULL)
	`).Scan(&total, &embedded)
	st := EmbedStatus{
		Total:    total,
		Embedded: embedded,
		Pending:  total - embedded,
		Via:      "third-party-middleware",
	}
	if e.embed != nil {
		st.BaseURL = e.embed.BaseURL()
		rctx, rcancel := context.WithTimeout(context.Background(), 2*time.Second)
		h, err := e.embed.Health(rctx)
		rcancel()
		if err == nil {
			st.Ready = h.OK && h.Ready
			st.LLMReady = st.Ready
			st.Mode = h.Mode
			st.Model = h.Model
			st.Upstream = h.Upstream
			if h.Via != "" {
				st.Via = h.Via
			}
		}
	}
	return st
}

type ReindexResult struct {
	OK     int         `json:"ok"`
	Failed int         `json:"failed"`
	Errors []string    `json:"errors,omitempty"`
	Status EmbedStatus `json:"status"`
}

func (e *Engine) ReindexAll() ReindexResult {
	res := ReindexResult{Errors: []string{}}
	if e.embed == nil {
		res.Errors = append(res.Errors, "embed middleware 未配置")
		res.Status = e.EmbedStatus()
		return res
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	out, err := e.embed.Reindex(ctx)
	if err != nil {
		res.Errors = append(res.Errors, err.Error())
		res.Status = e.EmbedStatus()
		return res
	}
	if v, ok := out["ok"].(float64); ok {
		res.OK = int(v)
	}
	if v, ok := out["failed"].(float64); ok {
		res.Failed = int(v)
	}
	if arr, ok := out["errors"].([]any); ok {
		for _, item := range arr {
			if s, ok := item.(string); ok {
				res.Errors = append(res.Errors, s)
			}
		}
	}
	res.Status = e.EmbedStatus()
	return res
}

func (e *Engine) Retrieve(query string, topK int) []Hit {
	return e.RetrieveFor(query, topK, Access{PublicOnly: true})
}

func (e *Engine) RetrieveFor(query string, topK int, access Access) []Hit {
	if topK <= 0 {
		topK = 3
	}
	kw := e.retrieveKeyword(query, topK*2, access)
	vec := e.retrieveVector(query, topK*2, access)
	return mergeHits(kw, vec, topK)
}

func (e *Engine) retrieveKeyword(query string, topK int, access Access) []Hit {
	tokens := tokenize(query)
	e.mu.RLock()
	defer e.mu.RUnlock()

	hits := make([]Hit, 0)
	for _, d := range e.docs {
		if !d.Enabled || !docAllowed(*d, access) {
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

func (e *Engine) retrieveVector(query string, topK int, access Access) []Hit {
	if e.embed == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	raw, err := e.embed.Search(ctx, query, topK, embedclient.SearchFilter{
		PublicOnly: access.PublicOnly,
		GroupID:    access.GroupID,
		AllowAdmin: access.AllowAdmin,
	})
	if err != nil {
		log.Printf("rag middleware search: %v", err)
		return nil
	}
	e.mu.RLock()
	defer e.mu.RUnlock()
	hits := make([]Hit, 0, len(raw))
	for _, h := range raw {
		scaled := h.Score * 4.0
		if scaled < 0.6 {
			continue
		}
		d := store.KnowledgeDoc{
			ID: h.DocID, Title: h.Title, Category: h.Category,
			Content: h.Content, Tags: h.Tags, Enabled: true,
			Visibility: h.Visibility, GroupID: h.GroupID,
		}
		if d.Tags == nil {
			d.Tags = []string{}
		}
		// Defense in depth: also check in-memory doc metadata when present.
		if cached, ok := e.docs[d.ID]; ok {
			d = *cached
		}
		if !docAllowed(d, access) {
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
