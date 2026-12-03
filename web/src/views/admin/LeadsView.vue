<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { api } from '../../lib/api'
import type { LeadUser } from '../../lib/types'
import { useAuthStore } from '../../stores/auth'

const router = useRouter()
const auth = useAuthStore()

const leads = ref<LeadUser[]>([])
const loading = ref(false)
const error = ref('')
const notice = ref('')
const query = ref('')
const stageFilter = ref<'all' | string>('all')
const onlyComplete = ref(false)
const groupFilter = ref('all')

const editing = ref<LeadUser | null>(null)
const form = ref({
  name: '',
  phone: '',
  address: '',
  groupId: '',
})
const saving = ref(false)

const stageLabel: Record<string, string> = {
  agent: '助手中',
  queued: '排队中',
  human: '接待中',
  closed: '已结束',
}

const groupOptions = computed(() => {
  const set = new Set<string>()
  for (const l of leads.value) {
    if (l.groupId) set.add(l.groupId)
  }
  return [...set].sort()
})

const filtered = computed(() => {
  let list = [...leads.value]
  if (stageFilter.value !== 'all') {
    list = list.filter((s) => s.stage === stageFilter.value)
  }
  if (groupFilter.value !== 'all') {
    list = list.filter((s) => s.groupId === groupFilter.value)
  }
  if (onlyComplete.value) {
    list = list.filter((s) => Boolean(s.phone && s.name && s.address))
  }
  const q = query.value.trim().toLowerCase()
  if (q) {
    list = list.filter((s) => {
      const blob = [s.name, s.phone, s.address, s.clientIp, s.groupId, s.csName]
        .filter(Boolean)
        .join(' ')
        .toLowerCase()
      return blob.includes(q)
    })
  }
  return list.sort((a, b) => b.updatedAt - a.updatedAt)
})

const stats = computed(() => {
  const total = leads.value.length
  const complete = leads.value.filter((s) => s.phone && s.name && s.address).length
  const withPhone = leads.value.filter((s) => s.phone).length
  return { total, complete, withPhone }
})

async function load() {
  loading.value = true
  error.value = ''
  try {
    leads.value = await api.leads()
  } catch (e) {
    error.value = e instanceof Error ? e.message : '加载失败'
  } finally {
    loading.value = false
  }
}

function openEdit(s: LeadUser) {
  editing.value = s
  form.value = {
    name: s.name || '',
    phone: s.phone || '',
    address: s.address || '',
    groupId: s.groupId || '',
  }
  notice.value = ''
}

function closeEdit() {
  editing.value = null
}

async function saveLead() {
  if (!editing.value) return
  saving.value = true
  error.value = ''
  notice.value = ''
  try {
    const payload: { name: string; phone: string; address: string; groupId?: string } = {
      name: form.value.name.trim(),
      phone: form.value.phone.trim(),
      address: form.value.address.trim(),
    }
    if (auth.user?.role === 'admin' && form.value.groupId.trim()) {
      payload.groupId = form.value.groupId.trim()
    }
    const updated = await api.updateLeadUser(editing.value.id, payload)
    const idx = leads.value.findIndex((s) => s.id === updated.id)
    if (idx >= 0) leads.value[idx] = updated
    else leads.value.unshift(updated)
    notice.value = '留资已更新'
    editing.value = updated
  } catch (e) {
    error.value = e instanceof Error ? e.message : '保存失败'
  } finally {
    saving.value = false
  }
}

function goDesk(s: LeadUser) {
  if (!s.sessionId) {
    notice.value = '该留资暂无关联会话'
    return
  }
  router.push({ name: 'desk', query: { session: s.sessionId } })
}

function formatTime(ts: number) {
  if (!ts) return '—'
  return new Date(ts).toLocaleString('zh-CN', {
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
  })
}

function completeness(s: LeadUser) {
  let n = 0
  if (s.name) n++
  if (s.phone) n++
  if (s.address) n++
  return n
}

onMounted(load)
</script>

<template>
  <div class="leads">
    <header class="head">
      <div>
        <h2>留资用户管理</h2>
        <p>
          留资写入独立用户库，按客服组隔离。
          <template v-if="auth.user?.role !== 'admin'">仅显示本分组留资。</template>
          <template v-else>管理员可查看全部分组。</template>
        </p>
      </div>
      <button class="btn btn-ghost" type="button" @click="load">刷新</button>
    </header>

    <div class="stats">
      <article><span>留资用户</span><strong>{{ stats.total }}</strong></article>
      <article><span>有手机号</span><strong>{{ stats.withPhone }}</strong></article>
      <article><span>留资齐全</span><strong>{{ stats.complete }}</strong></article>
    </div>

    <div class="toolbar">
      <div class="filters">
        <button
          v-for="f in [
            ['all', '全部'],
            ['agent', '助手中'],
            ['queued', '排队中'],
            ['human', '接待中'],
            ['closed', '已结束'],
          ] as const"
          :key="f[0]"
          class="btn btn-ghost"
          :class="{ on: stageFilter === f[0] }"
          type="button"
          @click="stageFilter = f[0]"
        >
          {{ f[1] }}
        </button>
        <label class="check">
          <input v-model="onlyComplete" type="checkbox" />
          仅齐全
        </label>
        <select v-if="auth.user?.role === 'admin'" v-model="groupFilter" class="field select">
          <option value="all">全部分组</option>
          <option v-for="g in groupOptions" :key="g" :value="g">{{ g }}</option>
        </select>
      </div>
      <input v-model="query" class="field" placeholder="搜索姓名 / 手机 / 地址 / IP / 分组" />
    </div>

    <p v-if="error" class="error">{{ error }}</p>
    <p v-if="notice" class="notice">{{ notice }}</p>

    <div class="grid">
      <section class="panel list">
        <h3>留资列表 {{ filtered.length }}{{ loading ? ' · 加载中' : '' }}</h3>
        <article
          v-for="s in filtered"
          :key="s.id"
          class="row-card"
          :class="{ active: editing?.id === s.id }"
        >
          <div class="top">
            <div>
              <strong>{{ s.name || '未留名' }}</strong>
              <span v-if="s.stage" class="chip">{{ stageLabel[s.stage] || s.stage }}</span>
              <span class="chip" :class="{ ok: completeness(s) === 3, warn: completeness(s) < 3 }">
                留资 {{ completeness(s) }}/3
              </span>
            </div>
            <span class="time">{{ formatTime(s.updatedAt) }}</span>
          </div>
          <p>
            <template v-if="s.phone">{{ s.phone }} · </template>
            <template v-if="s.address">{{ s.address }} · </template>
            <template v-if="s.clientIp">IP {{ s.clientIp }} · </template>
            分组 {{ s.groupId || '—' }}
            <template v-if="s.csName"> · 接待 {{ s.csName }}</template>
          </p>
          <p v-if="s.userLat || s.userLng" class="meta">
            坐标 {{ s.userLat }}, {{ s.userLng }}
          </p>
          <div class="actions">
            <button class="btn btn-ghost" type="button" @click="openEdit(s)">编辑</button>
            <button
              class="btn btn-ghost"
              type="button"
              :disabled="!s.sessionId"
              @click="goDesk(s)"
            >
              去接待台
            </button>
          </div>
        </article>
        <p v-if="!filtered.length && !loading" class="empty">暂无留资用户</p>
      </section>

      <section class="panel">
        <h3>{{ editing ? '编辑留资用户' : '留资详情' }}</h3>
        <template v-if="editing">
          <form class="form" @submit.prevent="saveLead">
            <label>
              姓名
              <input v-model="form.name" class="field" />
            </label>
            <label>
              手机号
              <input v-model="form.phone" class="field" />
            </label>
            <label>
              地址
              <input v-model="form.address" class="field" />
            </label>
            <label v-if="auth.user?.role === 'admin'">
              所属客服组
              <input v-model="form.groupId" class="field" placeholder="如 billing / product" />
            </label>
            <div v-else class="kv"><span>所属客服组</span><strong>{{ editing.groupId || '—' }}</strong></div>
            <div class="kv"><span>IP</span><strong>{{ editing.clientIp || '—' }}</strong></div>
            <div class="kv">
              <span>坐标</span>
              <strong>
                <template v-if="editing.userLat || editing.userLng">
                  {{ editing.userLat }}, {{ editing.userLng }}
                </template>
                <template v-else>—</template>
              </strong>
            </div>
            <div class="kv">
              <span>关联会话</span>
              <strong>{{ editing.sessionId ? editing.sessionId.slice(0, 8) + '…' : '—' }}</strong>
            </div>
            <div class="actions">
              <button class="btn btn-primary" type="submit" :disabled="saving">
                {{ saving ? '保存中…' : '保存' }}
              </button>
              <button class="btn btn-ghost" type="button" @click="closeEdit">取消</button>
            </div>
          </form>
        </template>
        <p v-else class="empty">选择左侧留资用户查看或编辑。</p>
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
  margin-bottom: 0.85rem;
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

.stats {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 0.65rem;
  margin-bottom: 0.85rem;
}

.stats article {
  padding: 0.75rem 0.9rem;
  border: 1px solid var(--line);
  background: color-mix(in srgb, var(--panel) 88%, transparent);
}

.stats span {
  display: block;
  color: var(--muted);
  font-size: 0.82rem;
}

.stats strong {
  display: block;
  margin-top: 0.2rem;
  font-size: 1.35rem;
  color: var(--ink);
}

.toolbar {
  display: flex;
  flex-wrap: wrap;
  gap: 0.65rem;
  justify-content: space-between;
  margin-bottom: 0.85rem;
}

.filters {
  display: flex;
  flex-wrap: wrap;
  gap: 0.4rem;
  align-items: center;
}

.filters .btn.on {
  background: color-mix(in srgb, var(--accent) 18%, transparent);
  color: var(--ink);
}

.check {
  display: inline-flex;
  gap: 0.35rem;
  align-items: center;
  color: var(--muted);
  font-size: 0.88rem;
}

.field {
  min-width: 12rem;
  padding: 0.45rem 0.65rem;
  border: 1px solid var(--line);
  background: var(--panel);
  color: var(--ink);
}

.field.select {
  min-width: 8rem;
}

.grid {
  display: grid;
  grid-template-columns: minmax(0, 1.2fr) minmax(0, 0.8fr);
  gap: 0.85rem;
}

.panel {
  border: 1px solid var(--line);
  background: color-mix(in srgb, var(--panel) 92%, transparent);
  padding: 0.85rem;
  min-height: 18rem;
}

.panel h3 {
  margin: 0 0 0.75rem;
  font-size: 0.95rem;
  color: var(--ink);
}

.list {
  max-height: 70vh;
  overflow: auto;
}

.row-card {
  padding: 0.7rem 0.75rem;
  border: 1px solid transparent;
  border-bottom: 1px solid var(--line);
}

.row-card.active {
  border-color: color-mix(in srgb, var(--accent) 45%, var(--line));
  background: color-mix(in srgb, var(--accent) 8%, transparent);
}

.row-card .top {
  display: flex;
  justify-content: space-between;
  gap: 0.5rem;
  align-items: start;
}

.row-card strong {
  color: var(--ink);
  margin-right: 0.35rem;
}

.row-card p {
  margin: 0.35rem 0 0;
  color: var(--muted);
  font-size: 0.88rem;
}

.row-card .meta {
  font-size: 0.8rem;
}

.chip {
  display: inline-block;
  margin-right: 0.25rem;
  padding: 0.08rem 0.4rem;
  border: 1px solid var(--line);
  font-size: 0.75rem;
  color: var(--muted);
}

.chip.ok {
  color: #1f6b3a;
  border-color: color-mix(in srgb, #1f6b3a 35%, var(--line));
}

.chip.warn {
  color: #8a5a12;
  border-color: color-mix(in srgb, #8a5a12 35%, var(--line));
}

.time {
  color: var(--muted);
  font-size: 0.78rem;
  white-space: nowrap;
}

.actions {
  display: flex;
  gap: 0.4rem;
  margin-top: 0.55rem;
}

.form {
  display: grid;
  gap: 0.7rem;
}

.form label {
  display: grid;
  gap: 0.3rem;
  color: var(--muted);
  font-size: 0.86rem;
}

.kv {
  display: flex;
  justify-content: space-between;
  gap: 0.75rem;
  padding: 0.35rem 0;
  border-bottom: 1px dashed var(--line);
  font-size: 0.88rem;
}

.kv span {
  color: var(--muted);
}

.kv strong {
  color: var(--ink);
  text-align: right;
}

.error {
  color: #a12622;
}

.notice {
  color: #1f6b3a;
}

.empty {
  color: var(--muted);
  margin: 1.2rem 0 0;
}

@media (max-width: 900px) {
  .grid {
    grid-template-columns: 1fr;
  }

  .toolbar {
    flex-direction: column;
    align-items: stretch;
  }

  .field {
    min-width: 0;
    width: 100%;
  }
}
</style>
