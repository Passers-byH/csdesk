package agent

import (
	"fmt"
	"strings"

	"github.com/csdesk/im-server/internal/rag"
)

// Bot is the pre-CS triage agent. It answers from RAG first, then offers human handoff.
type Bot struct {
	RAG *rag.Engine
}

type Reply struct {
	Content    string
	Source     string // rag | fallback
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
