<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { api } from '../../lib/api'
import type { KnowledgeDoc, RagHit } from '../../lib/types'

const docs = ref<KnowledgeDoc[]>([])
const hits = ref<RagHit[]>([])
const q = ref('')
const saving = ref(false)
const error = ref('')
const form = ref({
  id: '',
  title: '',
  category: 'general',
  content: '',
  tags: '',
  enabled: true,
})

const categories = [
  { id: 'general', label: '综合' },
  { id: 'billing', label: '账单' },
  { id: 'product', label: '产品' },
  { id: 'technical', label: '技术' },
  { id: 'account', label: '账号' },
]

async function load() {
  docs.value = await api.kbList()
}

function edit(doc: KnowledgeDoc) {
  form.value = {
    id: doc.id,
    title: doc.title,
    category: doc.category,
    content: doc.content,
    tags: doc.tags.join(','),
    enabled: doc.enabled,
  }
}

function reset() {
  form.value = {
    id: '',
    title: '',
    category: 'general',
    content: '',
    tags: '',
    enabled: true,
  }
}

async function save() {
  error.value = ''
  saving.value = true
  try {
    const payload = {
      id: form.value.id || undefined,
      title: form.value.title.trim(),
      category: form.value.category,
      content: form.value.content.trim(),
      tags: form.value.tags
        .split(/[,，]/)
        .map((t) => t.trim())
        .filter(Boolean),
      enabled: form.value.enabled,
    }
    if (form.value.id) await api.kbUpdate(form.value.id, payload)
    else await api.kbCreate(payload)
    reset()
    await load()
  } catch (e) {
    error.value = e instanceof Error ? e.message : '保存失败'
  } finally {
    saving.value = false
  }
}

async function remove(id: string) {
  await api.kbDelete(id)
  if (form.value.id === id) reset()
  await load()
}

async function search() {
  hits.value = await api.kbSearch(q.value.trim())
}

onMounted(load)
</script>

<template>
  <div class="kb">
    <header class="head">
      <div>
        <h2>RAG 知识库</h2>
        <p>关键词 + 向量混合检索；配置大模型密钥后可自动向量化并生成回答。</p>
      </div>
      <form class="search" @submit.prevent="search">
        <input v-model="q" class="field" placeholder="试检索：退款 / 发票 / 闪退" />
        <button class="btn btn-primary" type="submit">检索</button>
      </form>
    </header>

    <div v-if="hits.length" class="hits">
      <article v-for="h in hits" :key="h.doc.id">
        <strong>{{ h.doc.title }}</strong>
        <span class="chip">score {{ h.score.toFixed(2) }}</span>
        <p>{{ h.snippet }}</p>
      </article>
    </div>

    <div class="grid">
      <section class="panel">
        <h3>{{ form.id ? '编辑条目' : '新建条目' }}</h3>
        <form class="form" @submit.prevent="save">
          <label>
            标题
            <input v-model="form.title" class="field" required />
          </label>
          <label>
            分类
            <select v-model="form.category" class="field">
              <option v-for="c in categories" :key="c.id" :value="c.id">{{ c.label }}</option>
            </select>
          </label>
          <label>
            标签（逗号分隔）
            <input v-model="form.tags" class="field" placeholder="退款,订单" />
          </label>
          <label>
            正文
            <textarea v-model="form.content" class="field" rows="8" required />
          </label>
          <label class="check">
            <input v-model="form.enabled" type="checkbox" />
            启用
          </label>
          <p v-if="error" class="error">{{ error }}</p>
          <div class="actions">
            <button class="btn btn-primary" type="submit" :disabled="saving">
              {{ saving ? '保存中…' : '保存到知识库' }}
            </button>
            <button class="btn btn-ghost" type="button" @click="reset">清空</button>
          </div>
        </form>
      </section>

      <section class="panel list">
        <h3>全部条目 {{ docs.length }}</h3>
        <article v-for="d in docs" :key="d.id" class="doc">
          <div class="row">
            <strong>{{ d.title }}</strong>
            <span class="chip">{{ d.category }}</span>
          </div>
          <p>{{ d.content }}</p>
          <div class="row">
            <span class="tags">{{ d.tags.join(' · ') }}</span>
            <div class="actions">
              <button class="btn btn-ghost" type="button" @click="edit(d)">编辑</button>
              <button class="btn btn-ghost" type="button" @click="remove(d.id)">删除</button>
            </div>
          </div>
        </article>
      </section>
    </div>
  </div>
</template>

<style scoped>
.head {
  display: flex;
  justify-content: space-between;
  gap: 1rem;
  align-items: end;
  margin-bottom: 1rem;
  animation: rise-in 0.35s ease both;
}

.head h2 {
  margin: 0;
  font-family: var(--font-serif);
  color: var(--ink);
}

.head p {
  margin: 0.35rem 0 0;
  color: var(--muted);
}

.search {
  display: grid;
  grid-template-columns: 1fr auto;
  gap: 0.5rem;
  min-width: min(420px, 100%);
  align-items: center;
}

.search .btn {
  white-space: nowrap;
}

.hits {
  display: grid;
  gap: 0.55rem;
  margin-bottom: 1rem;
}

.hits article {
  padding: 0.75rem 0.9rem;
  border-radius: 14px;
  background: rgba(232, 146, 74, 0.1);
  border: 1px solid rgba(232, 146, 74, 0.25);
}

.hits p {
  margin: 0.35rem 0 0;
  color: var(--muted);
}

.grid {
  display: grid;
  grid-template-columns: 360px 1fr;
  gap: 0.85rem;
}

.panel {
  background: rgba(255, 250, 243, 0.7);
  border: 1px solid var(--line);
  border-radius: var(--radius);
  padding: 0.95rem;
}

.panel h3 {
  margin: 0 0 0.85rem;
  color: var(--ink);
}

.form {
  display: grid;
  gap: 0.7rem;
}

.form label {
  display: grid;
  gap: 0.35rem;
  font-size: 0.9rem;
}

.check {
  display: flex !important;
  align-items: center;
  gap: 0.45rem;
}

.actions {
  display: flex;
  gap: 0.45rem;
}

.error {
  color: var(--danger);
  margin: 0;
}

.list {
  max-height: calc(100dvh - 180px);
  overflow: auto;
}

.doc {
  padding: 0.8rem 0;
  border-bottom: 1px solid var(--line);
}

.doc .row {
  display: flex;
  justify-content: space-between;
  gap: 0.5rem;
  align-items: center;
}

.doc p {
  margin: 0.45rem 0;
  color: var(--muted);
  line-height: 1.5;
  display: -webkit-box;
  -webkit-line-clamp: 3;
  -webkit-box-orient: vertical;
  overflow: hidden;
}

.tags {
  color: var(--muted);
  font-size: 0.8rem;
}

@media (max-width: 960px) {
  .grid,
  .head {
    grid-template-columns: 1fr;
    display: grid;
  }
  .search {
    min-width: 0;
  }
}
</style>
