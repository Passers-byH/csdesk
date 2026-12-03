<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { api } from '../../lib/api'
import type { Session } from '../../lib/types'
import { useAuthStore } from '../../stores/auth'

const router = useRouter()
const auth = useAuthStore()

const leads = ref<Session[]>([])
const loading = ref(false)
const error = ref('')
const notice = ref('')
const query = ref('')
const stageFilter = ref<'all' | Session['stage']>('all')
const onlyComplete = ref(false)

const editing = ref<Session | null>(null)
const form = ref({
  leadName: '',
  phone: '',
  address: '',
})
const saving = ref(false)

const stageLabel: Record<string, string> = {
  agent: '助手中',
  queued: '排队中',
  human: '接待中',
  closed: '已结束',
}

const filtered = computed(() => {
  let list = [...leads.value]
  if (stageFilter.value !== 'all') {
    list = list.filter((s) => s.stage === stageFilter.value)
  }
  if (onlyComplete.value) {
    list = list.filter((s) => Boolean(s.phone && s.leadName && s.address))
  }
  const q = query.value.trim().toLowerCase()
  if (q) {
    list = list.filter((s) => {
      const blob = [
        s.leadName,
        s.userName,
        s.phone,
        s.address,
        s.clientIp,
        s.groupId,
        s.csName,
        s.summary,
      ]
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
  const complete = leads.value.filter((s) => s.phone && s.leadName && s.address).length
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

function openEdit(s: Session) {
  editing.value = s
  form.value = {
    leadName: s.leadName || s.userName || '',
    phone: s.phone || '',
    address: s.address || '',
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
    const updated = await api.updateLeadAsStaff(editing.value.id, {
      leadName: form.value.leadName.trim(),
      phone: form.value.phone.trim(),
      address: form.value.address.trim(),
    })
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

function goDesk(s: Session) {
  router.push({ name: 'desk', query: { session: s.id } })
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

function completeness(s: Session) {
  let n = 0
  if (s.leadName) n++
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
          汇总咨询留资（姓名 / 手机 / 地址 / IP）。
          <template v-if="auth.user?.role !== 'admin'">仅显示本组可见线索。</template>
        </p>
      </div>
      <button class="btn btn-ghost" type="button" @click="load">刷新</button>
    </header>

    <div class="stats">
      <article><span>线索数</span><strong>{{ stats.total }}</strong></article>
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
      </div>
      <input v-model="query" class="field" placeholder="搜索姓名 / 手机 / 地址 / IP" />
    </div>

    <p v-if="error" class="error">{{ error }}</p>
    <p v-if="notice" class="notice">{{ notice }}</p>

    <div class="grid">
      <section class="panel list">
        <h3>线索列表 {{ filtered.length }}{{ loading ? ' · 加载中' : '' }}</h3>
        <article v-for="s in filtered" :key="s.id" class="row-card" :class="{ active: editing?.id === s.id }">
          <div class="top">
            <div>
              <strong>{{ s.leadName || s.userName || '未留名' }}</strong>
              <span class="chip">{{ stageLabel[s.stage] || s.stage }}</span>
              <span class="chip" :class="{ ok: completeness(s) === 3, warn: completeness(s) < 3 }">
                留资 {{ completeness(s) }}/3
              </span>
            </div>
            <span class="time">{{ formatTime(s.updatedAt) }}</span>
          </div>
          <p>
            <template v-if="s.phone">📱 {{ s.phone }} · </template>
            <template v-if="s.address">{{ s.address }} · </template>
            <template v-if="s.clientIp">IP {{ s.clientIp }} · </template>
            分组 {{ s.groupId || s.skill || '—' }}
            <template v-if="s.csName"> · 接待 {{ s.csName }}</template>
          </p>
          <p v-if="s.userLat || s.userLng" class="meta">
            坐标 {{ s.userLat }}, {{ s.userLng }}
          </p>
          <div class="actions">
            <button class="btn btn-ghost" type="button" @click="openEdit(s)">编辑</button>
            <button class="btn btn-ghost" type="button" @click="goDesk(s)">去接待台</button>
          </div>
        </article>
        <p v-if="!filtered.length && !loading" class="empty">暂无留资线索</p>
      </section>

      <section class="panel">
        <h3>{{ editing ? '编辑留资' : '线索详情' }}</h3>
        <template v-if="editing">
          <form class="form" @submit.prevent="saveLead">
            <label>
              姓名
              <input v-model="form.leadName" class="field" />
            </label>
            <label>
              手机号
              <input v-model="form.phone" class="field" />
            </label>
            <label>
              地址
              <input v-model="form.address" class="field" />
            </label>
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
            <div class="kv"><span>会话</span><strong>{{ editing.id.slice(0, 8) }}…</strong></div>
            <div class="actions">
              <button class="btn btn-primary" type="submit" :disabled="saving">
                {{ saving ? '保存中…' : '保存' }}
              </button>
              <button class="btn btn-ghost" type="button" @click="closeEdit">取消</button>
            </div>
          </form>
        </template>
        <p v-else class="empty">选择左侧线索查看或编辑留资信息。</p>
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
  border-radius: 14px;
  background: rgba(255, 255, 255, 0.72);
  border: 1px solid rgba(11, 61, 74, 0.08);
}

.stats span {
  display: block;
  color: var(--muted);
  font-size: 0.82rem;
}

.stats strong {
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
  gap: 0.35rem;
  align-items: center;
}

.filters .on {
  background: rgba(11, 61, 74, 0.1);
}

.check {
  display: flex;
  align-items: center;
  gap: 0.35rem;
  margin-left: 0.35rem;
  color: var(--muted);
  font-size: 0.86rem;
}

.toolbar .field {
  min-width: min(280px, 100%);
}

.error {
  color: var(--danger);
}

.notice {
  color: var(--ok);
}

.grid {
  display: grid;
  grid-template-columns: 1fr minmax(280px, 340px);
  gap: 1rem;
}

@media (max-width: 960px) {
  .grid,
  .stats {
    grid-template-columns: 1fr;
  }
}

.panel {
  background: rgba(255, 255, 255, 0.72);
  border: 1px solid rgba(11, 61, 74, 0.08);
  border-radius: 16px;
  padding: 1rem 1.1rem;
}

.panel h3 {
  margin: 0 0 0.85rem;
  font-size: 1rem;
}

.list {
  display: grid;
  gap: 0.7rem;
  align-content: start;
  max-height: calc(100dvh - 260px);
  overflow: auto;
}

.row-card {
  padding: 0.8rem 0.85rem;
  border-radius: 12px;
  background: rgba(255, 255, 255, 0.9);
  border: 1px solid rgba(11, 61, 74, 0.06);
}

.row-card.active {
  border-color: rgba(11, 61, 74, 0.28);
  background: rgba(11, 61, 74, 0.04);
}

.top {
  display: flex;
  justify-content: space-between;
  gap: 0.5rem;
  align-items: center;
}

.top strong {
  margin-right: 0.4rem;
}

.time {
  color: var(--muted);
  font-size: 0.8rem;
  white-space: nowrap;
}

.row-card p {
  margin: 0.35rem 0 0;
  color: var(--muted);
  font-size: 0.86rem;
}

.meta {
  font-size: 0.8rem !important;
}

.chip {
  display: inline-block;
  margin-right: 0.3rem;
  font-size: 0.72rem;
  padding: 0.12rem 0.45rem;
  border-radius: 999px;
  background: rgba(11, 61, 74, 0.08);
}

.chip.ok {
  color: var(--ok);
  background: rgba(46, 125, 50, 0.12);
}

.chip.warn {
  color: var(--danger);
  background: rgba(180, 35, 24, 0.1);
}

.actions {
  display: flex;
  flex-wrap: wrap;
  gap: 0.45rem;
  margin-top: 0.55rem;
}

.form {
  display: grid;
  gap: 0.7rem;
}

.form label {
  display: grid;
  gap: 0.3rem;
  font-size: 0.86rem;
  color: var(--muted);
}

.field {
  width: 100%;
  border: 1px solid rgba(11, 61, 74, 0.14);
  border-radius: 10px;
  padding: 0.55rem 0.7rem;
  background: #fff;
  color: var(--ink);
}

.kv {
  display: flex;
  justify-content: space-between;
  gap: 0.75rem;
  font-size: 0.86rem;
}

.kv span {
  color: var(--muted);
}

.empty {
  margin: 0;
  color: var(--muted);
}
</style>
