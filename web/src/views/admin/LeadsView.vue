<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import DatePicker from '../../components/DatePicker.vue'
import { api } from '../../lib/api'
import type { CSGroup, LeadConvertResult, LeadPageSize, LeadSource, LeadUser } from '../../lib/types'
import { LEAD_CONVERT_OPTIONS, LEAD_PAGE_SIZES, LEAD_SOURCE_OPTIONS } from '../../lib/types'
import { useAuthStore } from '../../stores/auth'

const router = useRouter()
const auth = useAuthStore()

const leads = ref<LeadUser[]>([])
const groups = ref<CSGroup[]>([])
const loading = ref(false)
const error = ref('')
const notice = ref('')
const query = ref('')
const stageFilter = ref<'all' | string>('all')
const convertFilter = ref<'all' | string>('all')
const sourceFilter = ref<'all' | LeadSource | string>('all')
const onlyComplete = ref(false)
const groupFilter = ref('all')
const createdFrom = ref('')
const createdTo = ref('')
const signedFrom = ref('')
const signedTo = ref('')
const endedFrom = ref('')
const endedTo = ref('')

const page = ref(1)
const pageSize = ref<LeadPageSize>(10)
const total = ref(0)
const withPhone = ref(0)
const complete = ref(0)

const editing = ref<LeadUser | null>(null)
const form = ref({
  name: '',
  phone: '',
  address: '',
  groupId: '',
  convertResult: 'pending' as LeadConvertResult | string,
  convertNote: '',
  signedAtLocal: '',
  endedAtLocal: '',
  periodAmount: '' as string,
  deposit: '' as string,
})
const saving = ref(false)
const confirmOpen = ref(false)
const confirmSummary = ref('')

const convertLabel: Record<string, string> = Object.fromEntries(
  LEAD_CONVERT_OPTIONS.map((o) => [o.value, o.label]),
)
const sourceLabel: Record<string, string> = {
  ads: '广告页',
  chat: '聊天',
  staff: '坐席',
}

const stageLabel: Record<string, string> = {
  agent: '助手中',
  queued: '排队中',
  human: '接待中',
  closed: '已结束',
}

const stageFilters: [string, string][] = [
  ['all', '全部'],
  ['agent', '助手中'],
  ['queued', '排队中'],
  ['human', '接待中'],
  ['closed', '已结束'],
]

function setStage(stage: string) {
  stageFilter.value = stage
  resetAndLoad()
}

const totalPages = computed(() => Math.max(1, Math.ceil(total.value / pageSize.value)))

const pageNumbers = computed(() => {
  const max = totalPages.value
  const cur = page.value
  const window = 5
  let start = Math.max(1, cur - Math.floor(window / 2))
  let end = Math.min(max, start + window - 1)
  start = Math.max(1, end - window + 1)
  const out: number[] = []
  for (let i = start; i <= end; i++) out.push(i)
  return out
})

const stats = computed(() => ({
  total: total.value,
  complete: complete.value,
  withPhone: withPhone.value,
}))

async function load() {
  loading.value = true
  error.value = ''
  try {
    const res = await api.leads({
      page: page.value,
      pageSize: pageSize.value,
      stage: stageFilter.value,
      convertResult: convertFilter.value,
      source: sourceFilter.value,
      q: query.value,
      groupId: auth.user?.role === 'admin' ? groupFilter.value : undefined,
      onlyComplete: onlyComplete.value,
      createdFrom: createdFrom.value || undefined,
      createdTo: createdTo.value || undefined,
      signedFrom: signedFrom.value || undefined,
      signedTo: signedTo.value || undefined,
      endedFrom: endedFrom.value || undefined,
      endedTo: endedTo.value || undefined,
    })
    leads.value = res.items || []
    total.value = res.total
    page.value = res.page
    pageSize.value = (LEAD_PAGE_SIZES.includes(res.pageSize as LeadPageSize)
      ? res.pageSize
      : 10) as LeadPageSize
    withPhone.value = res.withPhone
    complete.value = res.complete
  } catch (e) {
    error.value = e instanceof Error ? e.message : '加载失败'
  } finally {
    loading.value = false
  }
}

function resetAndLoad() {
  page.value = 1
  void load()
}

function clearDateFilters() {
  createdFrom.value = ''
  createdTo.value = ''
  signedFrom.value = ''
  signedTo.value = ''
  endedFrom.value = ''
  endedTo.value = ''
  resetAndLoad()
}

function setPage(p: number) {
  if (p < 1 || p > totalPages.value || p === page.value) return
  page.value = p
  void load()
}

function setPageSize(size: LeadPageSize) {
  if (!LEAD_PAGE_SIZES.includes(size)) return
  pageSize.value = size
  page.value = 1
  void load()
}

function toDateInput(ts?: number) {
  if (!ts) return ''
  const d = new Date(ts)
  const pad = (n: number) => String(n).padStart(2, '0')
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`
}

function fromDateInput(v: string) {
  if (!v.trim()) return 0
  // yyyy-MM-dd → local midnight
  const m = /^(\d{4})-(\d{2})-(\d{2})$/.exec(v.trim())
  if (!m) return 0
  const t = new Date(Number(m[1]), Number(m[2]) - 1, Number(m[3])).getTime()
  return Number.isFinite(t) ? t : 0
}

function selectLead(s: LeadUser) {
  editing.value = s
  form.value = {
    name: s.name || '',
    phone: s.phone || '',
    address: s.address || '',
    groupId: s.groupId || '',
    convertResult: s.convertResult || 'pending',
    convertNote: s.convertNote || '',
    signedAtLocal: toDateInput(s.signedAt),
    endedAtLocal: toDateInput(s.endedAt),
    periodAmount:
      s.periodAmount != null && s.periodAmount !== 0
        ? String(Math.round(Number(s.periodAmount) * 100) / 100)
        : '',
    deposit:
      s.deposit != null && s.deposit !== 0
        ? String(Math.round(Number(s.deposit) * 100) / 100)
        : '',
  }
  notice.value = ''
  confirmOpen.value = false
}

function closeDetail() {
  editing.value = null
  confirmOpen.value = false
}

function moneyText(v: unknown) {
  if (v === null || v === undefined) return ''
  return String(v).trim()
}

function parseMoney(v: unknown, label: string) {
  const raw = moneyText(v)
  if (raw === '') return 0
  if (!/^\d+(\.\d{0,2})?$/.test(raw)) {
    throw new Error(`${label}最多保留两位小数`)
  }
  const n = Number(raw)
  if (!Number.isFinite(n) || n < 0) {
    throw new Error(`${label}格式不正确`)
  }
  // 规范化到分
  return Math.round(n * 100) / 100
}

function onMoneyInput(field: 'periodAmount' | 'deposit', ev: Event) {
  const el = ev.target as HTMLInputElement
  let v = el.value.replace(/[^\d.]/g, '')
  const firstDot = v.indexOf('.')
  if (firstDot >= 0) {
    v =
      v.slice(0, firstDot + 1) +
      v
        .slice(firstDot + 1)
        .replace(/\./g, '')
        .slice(0, 2)
  }
  form.value[field] = v
  el.value = v
}

function buildPayload(confirm: boolean) {
  if (!editing.value) return null
  const periodAmount = parseMoney(form.value.periodAmount, '每期金额')
  const deposit = parseMoney(form.value.deposit, '押金')
  // 仅提交转化字段；姓名/手机/地址等留资信息只读
  return {
    convertResult: form.value.convertResult,
    convertNote: moneyText(form.value.convertNote),
    signedAt: fromDateInput(form.value.signedAtLocal),
    endedAt: fromDateInput(form.value.endedAtLocal),
    periodAmount,
    deposit,
    confirm,
  } satisfies Parameters<typeof api.updateLeadUser>[1]
}

function requestSave() {
  if (!editing.value) return
  error.value = ''
  notice.value = ''
  const prev = editing.value.convertResult || 'pending'
  const next = form.value.convertResult || 'pending'
  if (prev !== next) {
    confirmSummary.value = `将转化结果从「${convertLabel[prev] || prev}」改为「${convertLabel[next] || next}」？此操作需二次确认。`
    confirmOpen.value = true
    return
  }
  void saveLead(false)
}

async function saveLead(confirm: boolean) {
  if (!editing.value) return
  saving.value = true
  error.value = ''
  notice.value = ''
  try {
    const payload = buildPayload(confirm)
    if (!payload) return
    const updated = await api.updateLeadUser(editing.value.id, payload)
    const idx = leads.value.findIndex((s) => s.id === updated.id)
    if (idx >= 0) leads.value[idx] = updated
    notice.value = confirm ? '转化结果已确认更新' : '转化信息已更新'
    selectLead(updated)
    confirmOpen.value = false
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

let searchTimer: ReturnType<typeof setTimeout> | null = null
watch(query, () => {
  if (searchTimer) clearTimeout(searchTimer)
  searchTimer = setTimeout(() => {
    page.value = 1
    void load()
  }, 300)
})

onMounted(async () => {
  try {
    groups.value = await api.csGroups()
  } catch {
    groups.value = []
  }
  await load()
})
</script>

<template>
  <div class="leads">
    <header class="head">
      <div>
        <h2>留资用户管理</h2>
        <p>
          区分广告页留资与聊天留资；用户在对话中发送号码/姓名等会自动建档。转化结果需手动登记，变更须二次确认。
          <template v-if="auth.user?.role !== 'admin'">仅显示本分组留资。</template>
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
          v-for="f in stageFilters"
          :key="f[0]"
          class="btn btn-ghost"
          :class="{ on: stageFilter === f[0] }"
          type="button"
          @click="setStage(f[0])"
        >
          {{ f[1] }}
        </button>
        <select v-model="convertFilter" class="field select" @change="resetAndLoad">
          <option value="all">全部转化</option>
          <option v-for="o in LEAD_CONVERT_OPTIONS" :key="o.value" :value="o.value">
            {{ o.label }}
          </option>
        </select>
        <select v-model="sourceFilter" class="field select" @change="resetAndLoad">
          <option v-for="o in LEAD_SOURCE_OPTIONS" :key="o.value" :value="o.value">
            {{ o.label }}
          </option>
        </select>
        <label class="check">
          <input
            v-model="onlyComplete"
            type="checkbox"
            @change="resetAndLoad"
          />
          仅齐全
        </label>
        <select
          v-if="auth.user?.role === 'admin'"
          v-model="groupFilter"
          class="field select"
          @change="resetAndLoad"
        >
          <option value="all">全部分组</option>
          <option v-for="g in groups" :key="g.id" :value="g.id">{{ g.name || g.id }}</option>
        </select>
      </div>
      <input v-model="query" class="field" placeholder="搜索姓名 / 手机 / 地址 / IP / 分组" />
    </div>

    <div class="date-filters">
      <div class="date-row">
        <span>创建时间</span>
        <DatePicker v-model="createdFrom" placeholder="开始日期" />
        <span class="sep">至</span>
        <DatePicker v-model="createdTo" placeholder="结束日期" />
      </div>
      <div class="date-row">
        <span>签约时间</span>
        <DatePicker v-model="signedFrom" placeholder="开始日期" />
        <span class="sep">至</span>
        <DatePicker v-model="signedTo" placeholder="结束日期" />
      </div>
      <div class="date-row">
        <span>结束时间</span>
        <DatePicker v-model="endedFrom" placeholder="开始日期" />
        <span class="sep">至</span>
        <DatePicker v-model="endedTo" placeholder="结束日期" />
      </div>
      <button class="btn btn-ghost" type="button" @click="resetAndLoad">应用筛选</button>
      <button class="btn btn-ghost" type="button" @click="clearDateFilters">清空日期</button>
    </div>

    <p v-if="error" class="error">{{ error }}</p>
    <p v-if="notice" class="notice">{{ notice }}</p>

    <div class="grid">
      <div class="list-col">
        <section class="panel list">
          <h3>
            留资列表
            {{ total ? `${(page - 1) * pageSize + 1}–${Math.min(page * pageSize, total)} / ${total}` : '0' }}
            {{ loading ? ' · 加载中' : '' }}
          </h3>
          <article
            v-for="s in leads"
            :key="s.id"
            class="row-card"
            :class="{ active: editing?.id === s.id }"
            role="button"
            tabindex="0"
            @click="selectLead(s)"
            @keydown.enter.prevent="selectLead(s)"
          >
            <div class="top">
              <div>
                <strong>{{ s.name || '未留名' }}</strong>
                <span class="chip convert" :class="s.convertResult || 'pending'">
                  {{ convertLabel[s.convertResult || 'pending'] || s.convertResult }}
                </span>
                <span class="chip source" :class="s.source || 'chat'">
                  {{ sourceLabel[s.source || 'chat'] || s.source || '聊天' }}
                </span>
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
              <template v-if="s.periodAmount">每期 ¥{{ s.periodAmount }} · </template>
              <template v-if="s.deposit">押金 ¥{{ s.deposit }} · </template>
              分组 {{ s.groupId || '—' }}
              <template v-if="s.csName"> · 接待 {{ s.csName }}</template>
            </p>
          </article>
          <p v-if="!leads.length && !loading" class="empty">暂无留资用户</p>
        </section>

        <footer class="pager">
          <div class="sizes">
            <span>每页</span>
            <button
              v-for="size in LEAD_PAGE_SIZES"
              :key="size"
              class="btn btn-ghost"
              :class="{ on: pageSize === size }"
              type="button"
              @click="setPageSize(size)"
            >
              {{ size }}
            </button>
          </div>
          <div class="pages">
            <button class="btn btn-ghost" type="button" :disabled="page <= 1" @click="setPage(page - 1)">
              上一页
            </button>
            <button
              v-for="n in pageNumbers"
              :key="n"
              class="btn btn-ghost"
              :class="{ on: page === n }"
              type="button"
              @click="setPage(n)"
            >
              {{ n }}
            </button>
            <button
              class="btn btn-ghost"
              type="button"
              :disabled="page >= totalPages"
              @click="setPage(page + 1)"
            >
              下一页
            </button>
          </div>
        </footer>
      </div>

      <section class="panel" lang="zh-CN">
        <h3>{{ editing ? '转化登记' : '留资详情' }}</h3>
        <template v-if="editing">
          <div class="readonly-block">
            <div class="kv"><span>姓名</span><strong>{{ editing.name || '—' }}</strong></div>
            <div class="kv"><span>手机号</span><strong>{{ editing.phone || '—' }}</strong></div>
            <div class="kv"><span>地址</span><strong>{{ editing.address || '—' }}</strong></div>
            <div class="kv">
              <span>留资来源</span>
              <strong>{{ sourceLabel[editing.source || 'chat'] || editing.source || '聊天' }}</strong>
            </div>
            <div class="kv"><span>所属客服组</span><strong>{{ editing.groupId || '—' }}</strong></div>
            <div class="kv"><span>IP</span><strong>{{ editing.clientIp || '—' }}</strong></div>
            <div class="kv">
              <span>关联会话</span>
              <strong>{{ editing.sessionId ? editing.sessionId.slice(0, 8) + '…' : '—' }}</strong>
            </div>
            <p class="hint">以上为用户留资信息，不可修改。</p>
          </div>

          <form class="form" @submit.prevent="requestSave">
            <h4 class="section-title">转化结果（手动）</h4>
            <label>
              转化结果
              <select v-model="form.convertResult" class="field">
                <option v-for="o in LEAD_CONVERT_OPTIONS" :key="o.value" :value="o.value">
                  {{ o.label }}
                </option>
              </select>
            </label>
            <label>
              转化备注
              <textarea
                v-model="form.convertNote"
                class="field area"
                rows="3"
                placeholder="跟进说明、签约说明等"
              />
            </label>
            <label>
              签约时间
              <DatePicker v-model="form.signedAtLocal" placeholder="选择签约日期" />
            </label>
            <label>
              结束时间
              <DatePicker v-model="form.endedAtLocal" placeholder="选择结束日期" />
            </label>
            <div class="money-row">
              <label>
                每期金额（元）
                <input
                  :value="form.periodAmount"
                  class="field"
                  type="text"
                  inputmode="decimal"
                  placeholder="0.00"
                  @input="onMoneyInput('periodAmount', $event)"
                />
              </label>
              <label>
                押金（元）
                <input
                  :value="form.deposit"
                  class="field"
                  type="text"
                  inputmode="decimal"
                  placeholder="0.00"
                  @input="onMoneyInput('deposit', $event)"
                />
              </label>
            </div>
            <div v-if="editing.convertAt" class="kv">
              <span>上次转化确认</span>
              <strong>{{ formatTime(editing.convertAt) }} · {{ editing.convertBy || '—' }}</strong>
            </div>
            <div class="actions">
              <button class="btn btn-primary" type="submit" :disabled="saving">
                {{ saving ? '保存中…' : '保存转化' }}
              </button>
              <button
                class="btn btn-ghost"
                type="button"
                :disabled="!editing.sessionId"
                @click="goDesk(editing)"
              >
                去接待台
              </button>
              <button class="btn btn-ghost" type="button" @click="closeDetail">关闭</button>
            </div>
          </form>
        </template>
        <p v-else class="empty">点击左侧列表查看详情并登记转化。</p>
      </section>
    </div>

    <div v-if="confirmOpen" class="modal-mask" @click.self="confirmOpen = false">
      <div class="modal" role="dialog" aria-modal="true">
        <h3>二次确认</h3>
        <p>{{ confirmSummary }}</p>
        <ul class="confirm-meta">
          <li>备注：{{ form.convertNote.trim() || '（无）' }}</li>
          <li>签约时间：{{ form.signedAtLocal || '未填' }}</li>
          <li>结束时间：{{ form.endedAtLocal || '未填' }}</li>
          <li>每期金额：{{ form.periodAmount || '0' }} 元</li>
          <li>押金：{{ form.deposit || '0' }} 元</li>
        </ul>
        <div class="actions">
          <button class="btn btn-primary" type="button" :disabled="saving" @click="saveLead(true)">
            {{ saving ? '提交中…' : '确认修改' }}
          </button>
          <button class="btn btn-ghost" type="button" :disabled="saving" @click="confirmOpen = false">
            取消
          </button>
        </div>
      </div>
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

.filters .btn.on,
.pager .btn.on {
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
  /* 与全局 .field 一致：纸色底、圆角、内边距 */
  width: auto;
  border: 1px solid var(--line);
  background: rgba(255, 250, 243, 0.9);
  border-radius: 14px;
  padding: 0.75rem 0.9rem;
  color: var(--ink);
  outline: none;
  transition: border-color 0.15s ease, box-shadow 0.15s ease;
}

.field:focus {
  border-color: var(--ink-soft);
  box-shadow: 0 0 0 3px rgba(26, 90, 107, 0.15);
}

.field.select {
  min-width: 8rem;
}

.grid {
  display: grid;
  grid-template-columns: minmax(0, 1.2fr) minmax(0, 0.8fr);
  gap: 0.85rem;
  align-items: start;
}

.list-col {
  display: flex;
  flex-direction: column;
  gap: 0.65rem;
  min-width: 0;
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
  cursor: pointer;
}

.row-card:hover {
  background: color-mix(in srgb, var(--accent) 5%, transparent);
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

.chip.source.ads {
  color: var(--amber-deep);
  border-color: color-mix(in srgb, var(--accent) 45%, var(--line));
  background: color-mix(in srgb, var(--accent) 12%, transparent);
}

.chip.source.chat {
  color: var(--ink);
  border-color: color-mix(in srgb, var(--ink) 25%, var(--line));
}

.chip.source.staff {
  color: #1f6b3a;
  border-color: color-mix(in srgb, #1f6b3a 35%, var(--line));
}

.chip.convert.pending {
  color: var(--muted);
}

.chip.convert.following {
  color: #1a5f8a;
  border-color: color-mix(in srgb, #1a5f8a 35%, var(--line));
}

.chip.convert.signed {
  color: #1f6b3a;
  border-color: color-mix(in srgb, #1f6b3a 35%, var(--line));
}

.chip.convert.lost {
  color: #8a3a12;
  border-color: color-mix(in srgb, #8a3a12 35%, var(--line));
}

.chip.convert.ended {
  color: #555;
  border-color: var(--line);
}

.section-title {
  margin: 0.4rem 0 0;
  font-size: 0.9rem;
  color: var(--ink);
}

.money-row {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 0.65rem;
}

.field.area {
  resize: vertical;
  min-height: 4rem;
  font: inherit;
}

.date-filters {
  display: flex;
  flex-wrap: wrap;
  gap: 0.65rem 0.85rem;
  align-items: end;
  margin-bottom: 0.85rem;
  padding: 0.75rem 0.85rem;
  border: 1px solid var(--line);
  background: color-mix(in srgb, var(--paper) 88%, transparent);
}

.date-row {
  display: grid;
  grid-template-columns: 4.5rem minmax(8rem, 10rem) auto minmax(8rem, 10rem);
  gap: 0.4rem;
  align-items: center;
}

.date-row > span:first-child {
  color: var(--muted);
  font-size: 0.86rem;
}

.date-row .sep {
  color: var(--muted);
  font-size: 0.82rem;
}

.modal-mask {
  position: fixed;
  inset: 0;
  background: rgba(0, 0, 0, 0.55);
  display: grid;
  place-items: center;
  z-index: 60;
  padding: 1rem;
}

.modal {
  width: min(28rem, 100%);
  background: var(--paper);
  border: 1px solid var(--line);
  padding: 1.1rem 1.2rem;
  box-shadow: var(--shadow);
  color: var(--text);
}

.modal h3 {
  margin: 0 0 0.5rem;
  color: var(--ink);
}

.modal p {
  margin: 0;
  color: var(--ink);
  line-height: 1.45;
}

.confirm-meta {
  margin: 0.75rem 0 1rem;
  padding-left: 1.1rem;
  color: var(--muted);
  font-size: 0.88rem;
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

.pager {
  display: flex;
  flex-wrap: wrap;
  gap: 0.65rem;
  justify-content: space-between;
  align-items: center;
  padding: 0.65rem 0.75rem;
  border: 1px solid var(--line);
  background: color-mix(in srgb, var(--panel) 92%, transparent);
}

.readonly-block {
  margin-bottom: 0.85rem;
}

.readonly-block .hint {
  margin: 0.55rem 0 0;
  color: var(--muted);
  font-size: 0.82rem;
}

.sizes,
.pages {
  display: flex;
  flex-wrap: wrap;
  gap: 0.3rem;
  align-items: center;
}

.sizes span {
  color: var(--muted);
  font-size: 0.85rem;
  margin-right: 0.15rem;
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
