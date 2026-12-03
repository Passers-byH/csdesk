package agent

import (
	"context"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/csdesk/im-server/internal/llm"
	"github.com/csdesk/im-server/internal/rag"
)

// Bot is the pre-CS triage agent. It answers from RAG (+ optional LLM), then offers human handoff.
type Bot struct {
	RAG *rag.Engine
	LLM *llm.Client
}

type Reply struct {
	Content    string
	Source     string // rag | llm | fallback | system
	Hits       []rag.Hit
	Skill      string
	SuggestCS  bool
	Confidence float64
}

func (b *Bot) Handle(userText string) Reply {
	text := strings.TrimSpace(userText)
	lower := strings.ToLower(text)

	if isEscalateIntent(lower) {
		hits := b.RAG.Retrieve(text, 2)
		skill := rag.InferSkill(text, hits)
		return Reply{
			Content:    "好的，正在为您转接人工客服。请稍候，系统会按问题类型分配最合适的坐席。",
			Source:     "system",
			Hits:       hits,
			Skill:      skill,
			SuggestCS:  true,
			Confidence: 1,
		}
	}

	hits := b.RAG.Retrieve(text, 3)
	skill := rag.InferSkill(text, hits)

	if reply, ok := b.tryLLM(text, hits, skill); ok {
		return reply
	}

	if len(hits) > 0 && hits[0].Score >= 1.2 {
		top := hits[0]
		refs := make([]string, 0, len(hits))
		for _, h := range hits {
			if h.Score >= 0.8 {
				refs = append(refs, h.Doc.Title)
			}
		}
		msg := fmt.Sprintf("根据知识库「%s」：\n\n%s\n\n若仍未解决，可回复「转人工」接入专属客服。",
			top.Doc.Title, top.Doc.Content)
		if len(refs) > 1 {
			msg += "\n\n相关条目：" + strings.Join(refs, "、")
		}
		return Reply{
			Content:    msg,
			Source:     "rag",
			Hits:       hits,
			Skill:      skill,
			SuggestCS:  hits[0].Score < 2.5,
			Confidence: hits[0].Score,
		}
	}

	if len(hits) > 0 {
		top := hits[0]
		msg := fmt.Sprintf("我找到了可能相关的资料「%s」：\n%s\n\n这是否解决了您的问题？如需人工协助请回复「转人工」。",
			top.Doc.Title, top.Snippet)
		return Reply{
			Content:    msg,
			Source:     "rag",
			Hits:       hits,
			Skill:      skill,
			SuggestCS:  true,
			Confidence: hits[0].Score,
		}
	}

	return Reply{
		Content:   "这个问题我暂时没有十足把握。您可以补充更多细节，或直接回复「转人工」，我帮您分配对应客服（账单 / 产品 / 技术）。",
		Source:    "fallback",
		Skill:     skill,
		SuggestCS: true,
	}
}

func (b *Bot) tryLLM(userText string, hits []rag.Hit, skill string) (Reply, bool) {
	if b.LLM == nil || !b.LLM.Ready() || len(hits) == 0 {
		return Reply{}, false
	}
	// Require at least a weak retrieval hit before asking the model.
	if hits[0].Score < 0.7 {
		return Reply{}, false
	}

	var kb strings.Builder
	for i, h := range hits {
		if i >= 3 {
			break
		}
		fmt.Fprintf(&kb, "【%d】标题：%s\n分类：%s\n内容：%s\n\n", i+1, h.Doc.Title, h.Doc.Category, h.Doc.Content)
	}

	st := b.LLM.Settings()
	system := st.SystemPrompt
	if strings.TrimSpace(system) == "" {
		system = "你是澄听智能客服助手。请基于知识库片段回答，勿编造政策。资料不足时建议转人工。"
	}
	user := fmt.Sprintf("知识库片段：\n%s\n用户问题：%s\n\n请用简洁中文回答。若知识库不足以回答，明确说明并建议转人工。", kb.String(), userText)

	ctx, cancel := context.WithTimeout(context.Background(), 35*time.Second)
	defer cancel()
	answer, err := b.LLM.Chat(ctx, system, user)
	if err != nil {
		log.Printf("llm chat: %v", err)
		return Reply{}, false
	}
	if answer == "" {
		return Reply{}, false
	}
	if !strings.Contains(answer, "转人工") {
		answer += "\n\n如需人工协助，可回复「转人工」。"
	}
	return Reply{
		Content:    answer,
		Source:     "llm",
		Hits:       hits,
		Skill:      skill,
		SuggestCS:  hits[0].Score < 2.0 || strings.Contains(answer, "转人工"),
		Confidence: hits[0].Score,
	}, true
}

func isEscalateIntent(s string) bool {
	keys := []string{"转人工", "人工客服", "人工", "找客服", "真人", "转接"}
	for _, k := range keys {
		if strings.Contains(s, k) {
			return true
		}
	}
	return false
}

// IsExplicitEscalate reports whether the user clearly asked for a human agent.
func IsExplicitEscalate(text string) bool {
	return isEscalateIntent(strings.ToLower(strings.TrimSpace(text)))
}

func Summarize(messages []string) string {
	if len(messages) == 0 {
		return "用户请求人工协助"
	}
	last := messages[len(messages)-1]
	if len([]rune(last)) > 80 {
		return string([]rune(last)[:80]) + "…"
	}
	return last
}
