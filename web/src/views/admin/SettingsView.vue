<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { api } from '../../lib/api'
import type { EmbedStatus, LLMSettings } from '../../lib/types'

const loading = ref(false)
const saving = ref(false)
const testing = ref(false)
const reindexing = ref(false)
const error = ref('')
const notice = ref('')
const embed = ref<EmbedStatus | null>(null)

const form = ref({
  provider: 'openai_compatible',
  apiBase: 'https://api.openai.com/v1',
  apiKey: '',
  clearApiKey: false,
  chatModel: 'gpt-4o-mini',
  embedModel: 'text-embedding-3-small',
  embedDim: 1536,
  temperature: 0.3,
  systemPrompt: '',
  enabled: false,
  apiKeyMasked: '',
  hasApiKey: false,
})

function applySettings(s: LLMSettings) {
  form.value = {
    provider: s.provider || 'openai_compatible',
    apiBase: s.apiBase,
    apiKey: '',
    clearApiKey: false,
    chatModel: s.chatModel,
    embedModel: s.embedModel,
    embedDim: s.embedDim || 1536,
    temperature: s.temperature,
    systemPrompt: s.systemPrompt,
    enabled: s.enabled,
    apiKeyMasked: s.apiKeyMasked,
    hasApiKey: s.hasApiKey,
  }
}

async function load() {
  loading.value = true
  error.value = ''
  try {
    const [settings, status] = await Promise.all([api.llmSettings(), api.kbEmbedStatus()])
    applySettings(settings)
    embed.value = status
  } catch (e) {
    error.value = e instanceof Error ? e.message : '加载失败'
  } finally {
    loading.value = false
  }
}

async function save() {
  saving.value = true
  error.value = ''
  notice.value = ''
  try {
    const payload: Record<string, unknown> = {
      provider: form.value.provider,
      apiBase: form.value.apiBase.trim(),
      chatModel: form.value.chatModel.trim(),
      embedModel: form.value.embedModel.trim(),
      embedDim: Number(form.value.embedDim) || 1536,
      temperature: Number(form.value.temperature),
      systemPrompt: form.value.systemPrompt,
      enabled: form.value.enabled,
    }
    if (form.value.clearApiKey) payload.clearApiKey = true
    else if (form.value.apiKey.trim()) payload.apiKey = form.value.apiKey.trim()
    const saved = await api.saveLLMSettings(payload)
    applySettings(saved)
    embed.value = await api.kbEmbedStatus()
    notice.value = '大模型配置已保存'
  } catch (e) {
    error.value = e instanceof Error ? e.message : '保存失败'
  } finally {
    saving.value = false
  }
}

async function test() {
  testing.value = true
  error.value = ''
  notice.value = ''
  try {
    const res = await api.testLLM()
    notice.value = `连通成功：${res.reply}`
  } catch (e) {
    error.value = e instanceof Error ? e.message : '测试失败'
  } finally {
    testing.value = false
  }
}

async function reindex() {
  reindexing.value = true
  error.value = ''
  notice.value = ''
  try {
    const res = await api.kbReindex()
    embed.value = res.status
    if (res.failed > 0) {
      error.value = `向量化完成：成功 ${res.ok}，失败 ${res.failed}${(res.errors || []).length ? ' · ' + res.errors![0] : ''}`
    } else {
      notice.value = `知识库向量化完成：${res.ok} 条`
    }
  } catch (e) {
    error.value = e instanceof Error ? e.message : '向量化失败'
  } finally {
    reindexing.value = false
  }
}

onMounted(load)
</script>

<template>
  <div class="settings">
    <header class="head">
      <div>
        <h2>大模型配置</h2>
        <p>配置 OpenAI 兼容接口的密钥与模型；启用后智能助手将基于向量检索生成回答。</p>
      </div>
      <div class="actions">
        <button type="button" class="ghost" :disabled="loading" @click="load">刷新</button>
        <button type="button" class="ghost" :disabled="testing || !form.enabled" @click="test">
          {{ testing ? '测试中…' : '测试连通' }}
        </button>
        <button type="button" class="primary" :disabled="saving" @click="save">
          {{ saving ? '保存中…' : '保存配置' }}
        </button>
      </div>
    </header>

    <p v-if="error" class="banner err">{{ error }}</p>
    <p v-if="notice" class="banner ok">{{ notice }}</p>

    <section class="panel">
      <div class="row switch-row">
        <div>
          <strong>启用大模型</strong>
          <p>关闭时仍使用关键词 RAG 回落，不调用外部 API。</p>
        </div>
        <label class="switch">
          <input v-model="form.enabled" type="checkbox" />
          <span>{{ form.enabled ? '已启用' : '未启用' }}</span>
        </label>
      </div>

      <label>
        <span>API Base</span>
        <input v-model="form.apiBase" placeholder="https://api.openai.com/v1" autocomplete="off" />
      </label>

      <label>
        <span>API Key</span>
        <input
          v-model="form.apiKey"
          type="password"
          :placeholder="form.hasApiKey ? `已配置 ${form.apiKeyMasked}（留空则保留）` : 'sk-…'"
          autocomplete="new-password"
        />
      </label>
      <label v-if="form.hasApiKey" class="inline">
        <input v-model="form.clearApiKey" type="checkbox" />
        <span>清除已保存的密钥</span>
      </label>

      <div class="grid2">
        <label>
          <span>对话模型</span>
          <input v-model="form.chatModel" placeholder="gpt-4o-mini" />
        </label>
        <label>
          <span>向量模型</span>
          <input v-model="form.embedModel" placeholder="text-embedding-3-small" />
        </label>
        <label>
          <span>向量维度</span>
          <input v-model.number="form.embedDim" type="number" min="1" />
        </label>
        <label>
          <span>温度</span>
          <input v-model.number="form.temperature" type="number" min="0" max="2" step="0.1" />
        </label>
      </div>

      <label>
        <span>系统提示词</span>
        <textarea v-model="form.systemPrompt" rows="5" />
      </label>
    </section>

    <section class="panel">
      <div class="row switch-row">
        <div>
          <strong>知识库向量化</strong>
          <p>
            已向量化
            <b>{{ embed?.embedded ?? '—' }}</b>
            /
            {{ embed?.total ?? '—' }}
            ，待处理 {{ embed?.pending ?? '—' }}
          </p>
        </div>
        <button
          type="button"
          class="primary"
          :disabled="reindexing || !form.enabled || !form.hasApiKey"
          @click="reindex"
        >
          {{ reindexing ? '向量化中…' : '全量重建向量' }}
        </button>
      </div>
      <p class="hint">
        条目保存时会自动尝试写入向量；更换模型或首次启用密钥后，请执行一次全量重建。
      </p>
    </section>
  </div>
</template>

<style scoped>
.settings {
  display: grid;
  gap: 1rem;
  max-width: 860px;
}

.head {
  display: flex;
  justify-content: space-between;
  gap: 1rem;
  align-items: flex-start;
  flex-wrap: wrap;
}

.head h2 {
  margin: 0;
  font-family: var(--font-serif);
  font-size: 1.55rem;
  color: var(--ink);
}

.head p {
  margin: 0.35rem 0 0;
  color: var(--muted);
  font-size: 0.92rem;
}

.actions {
  display: flex;
  gap: 0.55rem;
  flex-wrap: wrap;
}

.panel {
  display: grid;
  gap: 0.9rem;
  padding: 1.1rem 1.15rem;
  border: 1px solid var(--line);
  border-radius: 18px;
  background: rgba(255, 252, 247, 0.78);
}

.row {
  display: flex;
  justify-content: space-between;
  gap: 1rem;
  align-items: center;
}

.switch-row > div p {
  margin: 0.25rem 0 0;
  color: var(--muted);
  font-size: 0.86rem;
}

.switch {
  display: inline-flex;
  align-items: center;
  gap: 0.45rem;
  color: var(--ink);
  white-space: nowrap;
}

label {
  display: grid;
  gap: 0.35rem;
}

label.inline {
  display: flex;
  align-items: center;
  gap: 0.45rem;
}

label span {
  color: var(--muted);
  font-size: 0.82rem;
}

input,
textarea {
  width: 100%;
  border: 1px solid var(--line);
  border-radius: 12px;
  padding: 0.7rem 0.85rem;
  background: #fff;
  color: var(--ink);
  font: inherit;
}

textarea {
  resize: vertical;
  min-height: 120px;
}

.grid2 {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 0.85rem;
}

.primary,
.ghost {
  appearance: none;
  border-radius: 999px;
  padding: 0.55rem 1rem;
  font: inherit;
  cursor: pointer;
}

.primary {
  border: none;
  background: var(--ink);
  color: #fff7ec;
}

.ghost {
  border: 1px solid var(--line);
  background: transparent;
  color: var(--ink);
}

.primary:disabled,
.ghost:disabled {
  opacity: 0.55;
  cursor: not-allowed;
}

.banner {
  margin: 0;
  padding: 0.75rem 0.9rem;
  border-radius: 12px;
  font-size: 0.9rem;
}

.banner.err {
  background: rgba(176, 56, 48, 0.1);
  color: var(--danger);
}

.banner.ok {
  background: rgba(34, 120, 90, 0.1);
  color: var(--ok);
}

.hint {
  margin: 0;
  color: var(--muted);
  font-size: 0.84rem;
}

@media (max-width: 720px) {
  .grid2 {
    grid-template-columns: 1fr;
  }
  .row {
    flex-direction: column;
    align-items: stretch;
  }
}
</style>
