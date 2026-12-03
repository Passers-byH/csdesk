<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { api } from '../../lib/api'
import type { CSGroup, KnowledgeDoc, KnowledgeVisibility, RagHit } from '../../lib/types'
import { useAuthStore } from '../../stores/auth'

const auth = useAuthStore()
const docs = ref<KnowledgeDoc[]>([])
const groups = ref<CSGroup[]>([])
const hits = ref<RagHit[]>([])
const q = ref('')
const saving = ref(false)
const importing = ref(false)
const error = ref('')
const notice = ref('')
const scopeFilter = ref<'all' | 'public' | 'private'>('all')
const fileInput = ref<HTMLInputElement | null>(null)

const isAdmin = computed(() => auth.user?.role === 'admin')
const myGroupId = computed(
  () => auth.user?.groupId || auth.user?.skill || 'general',
)

const form = ref({
  id: '',
  title: '',
  category: 'general',
  content: '',
  tags: '',
  enabled: true,
  visibility: 'private' as KnowledgeVisibility,
  groupId: 'general',
})

const categories = [
  { id: 'general', label: '综合' },
  { id: 'billing', label: '账单' },
  { id: 'product', label: '产品' },
  { id: 'technical', label: '技术' },
  { id: 'account', label: '账号' },
]

const filteredDocs = computed(() => {
  let list = docs.value
  if (scopeFilter.value === 'public') list = list.filter((d) => d.visibility !== 'private')
  if (scopeFilter.value === 'private') list = list.filter((d) => d.visibility === 'private')
  return list
})

const groupName = (id?: string) => {
  if (!id) return ''
  return groups.value.find((g) => g.id === id)?.name || id
}

function canEdit(doc: KnowledgeDoc) {
  if (isAdmin.value) return true
  return doc.visibility === 'private' && (doc.groupId || '') === myGroupId.value
}

async function load() {
  error.value = ''
  try {
    const [d, g] = await Promise.all([api.kbList(), api.csGroups()])
    docs.value = d
    groups.value = g
    if (!isAdmin.value) {
      form.value.visibility = 'private'
      form.value.groupId = myGroupId.value
    }
  } catch (e) {
    error.value = e instanceof Error ? e.message : '加载失败'
  }
}

function edit(doc: KnowledgeDoc) {
  form.value = {
    id: doc.id,
    title: doc.title,
    category: doc.category,
    content: doc.content,
    tags: doc.tags.join(','),
    enabled: doc.enabled,
    visibility: doc.visibility === 'private' ? 'private' : 'public',
    groupId: doc.groupId || myGroupId.value,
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
    visibility: isAdmin.value ? 'public' : 'private',
    groupId: myGroupId.value,
  }
}

async function save() {
  error.value = ''
  notice.value = ''
  saving.value = true
  try {
    const visibility: KnowledgeVisibility = isAdmin.value ? form.value.visibility : 'private'
    const groupId = visibility === 'private' ? (isAdmin.value ? form.value.groupId : myGroupId.value) : ''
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
      visibility,
      groupId,
    }
    if (form.value.id) await api.kbUpdate(form.value.id, payload)
    else await api.kbCreate(payload)
    reset()
    notice.value = '知识条目已保存'
    await load()
  } catch (e) {
    error.value = e instanceof Error ? e.message : '保存失败'
  } finally {
    saving.value = false
  }
}

async function remove(doc: KnowledgeDoc) {
  if (!canEdit(doc)) return
  if (!confirm(`确认删除「${doc.title}」？`)) return
  await api.kbDelete(doc.id)
  if (form.value.id === doc.id) reset()
  await load()
}

async function search() {
  hits.value = await api.kbSearch(q.value.trim())
}

function pickImport() {
  fileInput.value?.click()
}

async function onImportFile(ev: Event) {
  const input = ev.target as HTMLInputElement
  const file = input.files?.[0]
  input.value = ''
  if (!file) return
  error.value = ''
  notice.value = ''
  const lower = file.name.toLowerCase()
  if (!/\.(pdf|docx|md|markdown|txt)$/.test(lower)) {
    error.value = '仅支持 PDF、Word(.docx)、Markdown(.md) 与文本(.txt)'
    return
  }
  importing.value = true
  try {
    const visibility: KnowledgeVisibility = isAdmin.value ? form.value.visibility : 'private'
    const groupId = visibility === 'private' ? (isAdmin.value ? form.value.groupId : myGroupId.value) : ''
    const doc = await api.kbImport(file, {
      title: form.value.title.trim() || undefined,
      category: form.value.category,
      tags: form.value.tags,
      visibility,
      groupId,
    })
    notice.value = `已导入「${doc.title}」（${doc.content.length} 字）`
    edit(doc)
    await load()
  } catch (e) {
    error.value = e instanceof Error ? e.message : '导入失败'
  } finally {
    importing.value = false
  }
}

onMounted(load)
</script>

<template>
  <div class="kb">
    <header class="page-head">
      <div>
        <h2>资料库</h2>
        <p>
          支持手写条目，也可导入 PDF / Word(.docx) / Markdown。公共资料全员可用，私有资料按客服组隔离。
          <template v-if="!isAdmin">你可维护本组（{{ groupName(myGroupId) }}）私有条目。</template>
        </p>
      </div>
      <form class="search" @submit.prevent="search">
        <input v-model="q" class="field" placeholder="试检索：退款 / 发票 / 闪退" />
        <button class="btn btn-primary" type="submit">检索</button>
      </form>
    </header>

    <div v-if="hits.length" class="hits">
      <article v-for="h in hits" :key="h.doc.id">
        <strong>{{ h.doc.title }}</strong>
        <span class="chip">{{ h.doc.visibility === 'private' ? '私有' : '公共' }}</span>
        <span class="chip">score {{ h.score.toFixed(2) }}</span>
        <p>{{ h.snippet }}</p>
      </article>
    </div>

    <div class="toolbar">
      <button
        v-for="f in [
          ['all', '全部'],
          ['public', '公共'],
          ['private', '私有'],
        ] as const"
        :key="f[0]"
        class="btn btn-ghost"
        :class="{ on: scopeFilter === f[0] }"
        type="button"
        @click="scopeFilter = f[0]"
      >
        {{ f[1] }}
      </button>
      <div class="import-actions">
        <input
          ref="fileInput"
          class="sr-only"
          type="file"
          accept=".pdf,.docx,.md,.markdown,.txt,application/pdf,application/vnd.openxmlformats-officedocument.wordprocessingml.document,text/markdown,text/plain"
          @change="onImportFile"
        />
        <button class="btn btn-accent" type="button" :disabled="importing" @click="pickImport">
          {{ importing ? '导入中…' : '导入文档' }}
        </button>
      </div>
    </div>

    <p v-if="error" class="error">{{ error }}</p>
    <p v-if="notice" class="notice">{{ notice }}</p>

    <div class="grid">
      <section class="panel">
        <h3>{{ form.id ? '编辑条目' : '新建 / 导入预览' }}</h3>
        <form class="form" @submit.prevent="save">
          <label>
            标题
            <input v-model="form.title" class="field" required placeholder="导入时可留空，默认用文件名" />
          </label>
          <label>
            可见范围
            <select v-model="form.visibility" class="field" :disabled="!isAdmin">
              <option v-if="isAdmin" value="public">公共资料库</option>
              <option value="private">私有资料库（按组隔离）</option>
            </select>
          </label>
          <label v-if="form.visibility === 'private'">
            归属客服组
            <select v-model="form.groupId" class="field" :disabled="!isAdmin">
              <option v-for="g in groups" :key="g.id" :value="g.id">{{ g.name }}</option>
            </select>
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
            <textarea
              v-model="form.content"
              class="field"
              rows="8"
              required
              placeholder="可手写，或先导入 PDF / Word / Markdown 再微调"
            />
          </label>
          <label class="check">
            <input v-model="form.enabled" type="checkbox" />
            启用
          </label>
          <div class="actions">
            <button class="btn btn-primary" type="submit" :disabled="saving">
              {{ saving ? '保存中…' : '保存到资料库' }}
            </button>
            <button class="btn btn-ghost" type="button" @click="reset">清空</button>
          </div>
        </form>
      </section>

      <section class="panel list">
        <h3>可见条目 {{ filteredDocs.length }}</h3>
        <article v-for="d in filteredDocs" :key="d.id" class="doc">
          <div class="row">
            <strong>{{ d.title }}</strong>
            <div class="chips">
              <span class="chip" :class="{ priv: d.visibility === 'private' }">
                {{ d.visibility === 'private' ? `私有·${groupName(d.groupId)}` : '公共' }}
              </span>
              <span class="chip">{{ d.category }}</span>
            </div>
          </div>
          <p>{{ d.content }}</p>
          <div class="row">
            <span class="tags">{{ d.tags.join(' · ') }}</span>
            <div class="actions">
              <button v-if="canEdit(d)" class="btn btn-ghost" type="button" @click="edit(d)">编辑</button>
              <button v-if="canEdit(d)" class="btn btn-ghost" type="button" @click="remove(d)">删除</button>
            </div>
          </div>
        </article>
        <p v-if="!filteredDocs.length" class="empty">暂无可见资料条目</p>
      </section>
    </div>
  </div>
</template>

<style scoped>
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

.toolbar {
  display: flex;
  flex-wrap: wrap;
  gap: 0.35rem;
  align-items: center;
  margin-bottom: 0.85rem;
}

.import-actions {
  margin-left: auto;
}

.sr-only {
  position: absolute;
  width: 1px;
  height: 1px;
  padding: 0;
  margin: -1px;
  overflow: hidden;
  clip: rect(0, 0, 0, 0);
  border: 0;
}

.hits {
  display: grid;
  gap: 0.55rem;
  margin-bottom: 1rem;
}

.hits article {
  padding: 0.75rem 0.9rem;
  border-radius: var(--radius-sm);
  background: color-mix(in srgb, var(--accent) 12%, transparent);
  border: 1px solid color-mix(in srgb, var(--accent) 30%, var(--line));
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

.form {
  display: grid;
  gap: 0.7rem;
}

.form label {
  display: grid;
  gap: 0.35rem;
  font-size: 0.9rem;
  color: var(--muted);
}

.check {
  display: flex !important;
  align-items: center;
  gap: 0.45rem;
}

.actions {
  display: flex;
  gap: 0.45rem;
  flex-wrap: wrap;
}

.list {
  max-height: calc(100dvh - 220px);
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

.chips {
  display: flex;
  gap: 0.35rem;
  flex-wrap: wrap;
}

.chip.priv {
  background: rgba(11, 61, 74, 0.12);
}

.tags {
  color: var(--muted);
  font-size: 0.8rem;
}

.empty {
  margin: 0;
  color: var(--muted);
}

@media (max-width: 960px) {
  .grid,
  .page-head {
    grid-template-columns: 1fr;
    display: grid;
  }
  .search {
    min-width: 0;
  }
  .import-actions {
    margin-left: 0;
  }
}
</style>
