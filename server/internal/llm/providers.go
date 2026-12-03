package llm

import "strings"

// Provider presets: OpenAI-compatible gateways for Qwen / DeepSeek.
// Embedding is always independent and routed via embed-middleware (third-party).
const (
	ProviderQwen     = "qwen"
	ProviderDeepSeek = "deepseek"
	ProviderCustom   = "custom"
)

const defaultEmbedBase = "https://dashscope.aliyuncs.com/compatible-mode/v1"
const defaultEmbedModel = "text-embedding-v2"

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
			ChatModel: "qwen-plus", EmbedModel: defaultEmbedModel, EmbedDim: 1536,
			EmbedAPIBase: defaultEmbedBase,
			Hint: "对话走千问。知识库向量一律经第三方 Embedding 中间件（默认仍可用 DashScope text-embedding-v2）。",
		},
		{
			ID: ProviderDeepSeek, Label: "DeepSeek",
			APIBase: "https://api.deepseek.com/v1",
			ChatModel: "deepseek-chat", EmbedModel: defaultEmbedModel, EmbedDim: 1536,
			EmbedAPIBase: defaultEmbedBase,
			Hint: "对话走 DeepSeek。向量不走 DeepSeek，统一经第三方 Embedding 中间件（请配置向量 API Key）。",
		},
		{
			ID: ProviderCustom, Label: "自定义兼容接口",
			APIBase: "", ChatModel: "", EmbedModel: defaultEmbedModel, EmbedDim: 1536,
			EmbedAPIBase: defaultEmbedBase,
			Hint: "对话可接任意 OpenAI 兼容网关；向量仍固定走第三方 Embedding 中间件。",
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
	case ProviderDeepSeek:
		if in.APIBase == "" || strings.Contains(in.APIBase, "openai.com") || strings.Contains(in.APIBase, "dashscope") {
			in.APIBase = "https://api.deepseek.com/v1"
		}
		if in.ChatModel == "" || strings.HasPrefix(in.ChatModel, "gpt-") || strings.HasPrefix(in.ChatModel, "qwen-") {
			in.ChatModel = "deepseek-chat"
		}
	default:
		if in.Provider == "" {
			in.Provider = ProviderCustom
		}
	}

	// Embedding settings are independent of chat provider — never overwrite a saved embed base with "".
	if in.EmbedAPIBase == "" || strings.Contains(strings.ToLower(in.EmbedAPIBase), "deepseek.com") {
		in.EmbedAPIBase = defaultEmbedBase
	}
	if in.EmbedModel == "" || strings.Contains(in.EmbedModel, "embedding-3") {
		in.EmbedModel = defaultEmbedModel
	}
	if in.EmbedDim <= 0 {
		in.EmbedDim = 1536
	}

	in.APIBase = strings.TrimRight(strings.TrimSpace(in.APIBase), "/")
	in.EmbedAPIBase = strings.TrimRight(strings.TrimSpace(in.EmbedAPIBase), "/")
}
