package llm

import "strings"

// Provider presets: OpenAI-compatible gateways for Qwen / DeepSeek.
const (
	ProviderQwen     = "qwen"
	ProviderDeepSeek = "deepseek"
	ProviderCustom   = "custom"
)

type ProviderPreset struct {
	ID           string `json:"id"`
	Label        string `json:"label"`
	APIBase      string `json:"apiBase"`
	ChatModel    string `json:"chatModel"`
	EmbedModel   string `json:"embedModel"`
	EmbedDim     int    `json:"embedDim"`
	EmbedAPIBase string `json:"embedApiBase"`
	Hint         string `json:"hint"`
}

func Presets() []ProviderPreset {
	return []ProviderPreset{
		{
			ID: ProviderQwen, Label: "通义千问 Qwen",
			APIBase: "https://dashscope.aliyuncs.com/compatible-mode/v1",
			ChatModel: "qwen-plus", EmbedModel: "text-embedding-v2", EmbedDim: 1536,
			Hint: "使用阿里云 DashScope 兼容模式。密钥为 DashScope API Key（sk-…）。对话与向量均可走千问。",
		},
		{
			ID: ProviderDeepSeek, Label: "DeepSeek",
			APIBase: "https://api.deepseek.com/v1",
			ChatModel: "deepseek-chat", EmbedModel: "text-embedding-v2", EmbedDim: 1536,
			EmbedAPIBase: "https://dashscope.aliyuncs.com/compatible-mode/v1",
			Hint: "对话走 DeepSeek；向量检索建议填千问 Embedding（下方「向量 API」可用同一或另一把 DashScope Key）。若不配向量，将回落关键词检索。",
		},
		{
			ID: ProviderCustom, Label: "自定义兼容接口",
			APIBase: "", ChatModel: "", EmbedModel: "", EmbedDim: 1536,
			Hint: "任意 OpenAI 兼容 /v1 网关（仍可不使用 OpenAI 官方）。",
		},
	}
}

func ApplyPreset(provider string, in *Settings) {
	provider = strings.ToLower(strings.TrimSpace(provider))
	in.Provider = provider
	switch provider {
	case ProviderQwen:
		if in.APIBase == "" || strings.Contains(in.APIBase, "openai.com") || strings.Contains(in.APIBase, "deepseek.com") {
			in.APIBase = "https://dashscope.aliyuncs.com/compatible-mode/v1"
		}
		if in.ChatModel == "" || strings.HasPrefix(in.ChatModel, "gpt-") || strings.HasPrefix(in.ChatModel, "deepseek-") {
			in.ChatModel = "qwen-plus"
		}
		if in.EmbedModel == "" || strings.Contains(in.EmbedModel, "embedding-3") {
			in.EmbedModel = "text-embedding-v2"
		}
		in.EmbedAPIBase = ""
		in.EmbedDim = 1536
	case ProviderDeepSeek:
		if in.APIBase == "" || strings.Contains(in.APIBase, "openai.com") || strings.Contains(in.APIBase, "dashscope") {
			in.APIBase = "https://api.deepseek.com/v1"
		}
		if in.ChatModel == "" || strings.HasPrefix(in.ChatModel, "gpt-") || strings.HasPrefix(in.ChatModel, "qwen-") {
			in.ChatModel = "deepseek-chat"
		}
		// DeepSeek has no public embedding API; default vector endpoint to Qwen.
		if in.EmbedAPIBase == "" {
			in.EmbedAPIBase = "https://dashscope.aliyuncs.com/compatible-mode/v1"
		}
		if in.EmbedModel == "" || strings.Contains(in.EmbedModel, "embedding-3") {
			in.EmbedModel = "text-embedding-v2"
		}
		in.EmbedDim = 1536
	default:
		if in.Provider == "" {
			in.Provider = ProviderCustom
		}
	}
	in.APIBase = strings.TrimRight(strings.TrimSpace(in.APIBase), "/")
	in.EmbedAPIBase = strings.TrimRight(strings.TrimSpace(in.EmbedAPIBase), "/")
}
