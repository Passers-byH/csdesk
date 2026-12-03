<script setup lang="ts">
import { computed, nextTick, onMounted, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import { api } from '../../lib/api'
import type { RagHit } from '../../lib/types'
import { useDeskStore } from '../../stores/desk'

defineOptions({ name: 'DeskView' })

const route = useRoute()
const desk = useDeskStore()
const draft = ref('')
const listEl = ref<HTMLElement | null>(null)
const filter = ref<'all' | 'queued' | 'mine' | 'agent' | 'human' | 'closed'>('all')
const query = ref('')
const skillFilter = ref('all')
const summaryDraft = ref('')
const leadNameDraft = ref('')
const phoneDraft = ref('')
const addressDraft = ref('')
const transferTo = ref('')
const showQuick = ref(false)
const showKb = ref(false)
const kbQ = ref('')
const kbHits = ref<RagHit[]>([])
const savingMeta = ref(false)
const savingLead = ref(false)
const notice = ref('')

const stageLabel: Record<string, string> = {
  agent: '助手中',
  queued: '排队中',
  human: '接待中',
  closed: '已结束',
}
const skillLabel: Record<string, string> = {
  billing: '账单',
  product: '产品',
  technical: '技术',
  general: '综合',
  account: '账号',
}

const quickReplies = [
  '您好，我是人工客服，已了解您的问题，正在为您处理。',
  '请提供一下订单号，方便我帮您查询。',
  '已为您登记，预计 1-3 个工作日反馈结果。',
  '退款将原路退回，到账时间以支付渠道为准。',
  '还有其他可以帮您的吗？',
  '感谢耐心等待，祝您生活愉快。',
]

const counts = computed(() => ({
  all: desk.sessions.filter((s) => s.stage !== 'closed').length,
  queued: desk.queue.length,
  mine: desk.mySessions.length,
  agent: desk.sessions.filter((s) => s.stage === 'agent').length,
  human: desk.sessions.filter((s) => s.stage === 'human').length,
  closed: desk.sessions.filter((s) => s.stage === 'closed').length,
}))

const filtered = computed(() => {
  let list = [...desk.sessions]
  switch (filter.value) {
    case 'queued':
      list = desk.queue
      break
    case 'mine':
      list = desk.mySessions
      break
    case 'agent':
    case 'human':
    case 'closed':
      list = list.filter((s) => s.stage === filter.value)
      break
    default:
      list = list.filter((s) => s.stage !== 'closed')
  }
  if (skillFilter.value !== 'all') {
    list = list.filter((s) => s.skill === skillFilter.value)
  }
  const q = query.value.trim().toLowerCase()
  if (q) {
    list = list.filter(
      (s) =>
        s.userName.toLowerCase().includes(q) ||
        s.summary.toLowerCase().includes(q) ||
        (desk.lastPreview[s.id] || '').toLowerCase().includes(q),
    )
  }
  return list
})

const onlineAgents = computed(() => desk.peerAgents)

const canReply = computed(
  () => desk.active?.stage === 'human' && desk.active.csId === desk.currentCsId,
)

const replyHint = computed(() => {
  if (!desk.active || desk.active.stage === 'closed') return ''
  if (desk.active.stage !== 'human') return '请先点击「接入」后再回复'
  if (desk.active.csId !== desk.currentCsId) {
    return `仅当前接待人可回复（归属：${desk.active.csName || '无人'}）。可点「接入」接管。`
  }
  if (!desk.connected) return '实时通道未连接，仍可通过发送按钮回复'
  return ''
})

watch(
  () => desk.activeMessages.length,
  async () => {
    await nextTick()
    if (listEl.value) listEl.value.scrollTop = listEl.value.scrollHeight
  },
)

watch(
  () => desk.active?.id,
  () => {
    summaryDraft.value = desk.active?.summary || ''
    leadNameDraft.value = desk.active?.leadName || ''
    phoneDraft.value = desk.active?.phone || ''
    addressDraft.value = desk.active?.address || ''
    transferTo.value = ''
    notice.value = ''
  },
)

watch(
  () => desk.queue.length,
  (n, prev) => {
    if (typeof prev === 'number' && n > prev) {
      notice.value = `有新的排队会话（${n}）`
    }
  },
)

function open(id: string) {
  desk.openSession(id)
}

async function send() {
  const text = draft.value.trim()
  if (!text || !canReply.value) return
  try {
    await desk.sendChat(text)
    draft.value = ''
    showQuick.value = false
  } catch (e) {
    errorBanner(e)
  }
}

async function takeActive() {
  if (!desk.active) return
  await take(desk.active.id)
}

function insertQuick(text: string) {
  draft.value = text
  showQuick.value = false
}

async function take(sessionId: string) {
  try {
    await desk.assign(sessionId)
    await desk.openSession(sessionId)
    notice.value = '已接入会话'
  } catch (e) {
    notice.value = ''
    errorBanner(e)
  }
}

function errorBanner(e: unknown) {
  const msg = e instanceof Error ? e.message : desk.lastError || '操作失败'
  notice.value = msg
}

async function saveSummary() {
  if (!desk.active) return
  savingMeta.value = true
  try {
    await desk.updateActiveMeta({ summary: summaryDraft.value.trim() })
    notice.value = '摘要已保存'
  } finally {
    savingMeta.value = false
  }
}

async function saveLeadInfo() {
  if (!desk.active) return
  const phone = phoneDraft.value.trim()
  if (!phone) {
    notice.value = '请先录入手机号'
    return
  }
  if (!/^1\d{10}$/.test(phone) && !/^\+?\d{6,20}$/.test(phone)) {
    notice.value = '手机号格式不正确'
    return
  }
  savingLead.value = true
  try {
    await desk.updateActiveLead({
      leadName: leadNameDraft.value.trim(),
      phone,
      address: addressDraft.value.trim(),
    })
    notice.value = '用户号码等信息已保存'
  } catch (e) {
    errorBanner(e)
  } finally {
    savingLead.value = false
  }
}

async function changeSkill(skill: string) {
  if (!desk.active) return
  await desk.updateActiveMeta({ skill })
  notice.value = `技能组已改为${skillLabel[skill] || skill}`
}

async function doTransfer() {
  if (!desk.active || !transferTo.value) return
  try {
    await desk.transfer(desk.active.id, transferTo.value)
    notice.value = '已转接给同组坐席'
  } catch (e) {
    errorBanner(e)
  }
}

async function searchKb() {
  kbHits.value = await api.kbSearch(kbQ.value.trim())
}

function useKbSnippet(hit: RagHit) {
  draft.value = `根据知识库「${hit.doc.title}」：\n${hit.doc.content}`
  showKb.value = false
}

function formatTime(ts: number) {
  return new Date(ts).toLocaleString('zh-CN', {
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
  })
}

function preview(id: string, fallback: string) {
  const text = desk.lastPreview[id] || fallback || '暂无消息'
  return text.length > 36 ? text.slice(0, 36) + '…' : text
}

onMounted(async () => {
  if (desk.active) summaryDraft.value = desk.active.summary || ''
  const sid = typeof route.query.session === 'string' ? route.query.session : ''
  if (sid) {
    try {
      await desk.openSession(sid)
      summaryDraft.value = desk.active?.summary || ''
    } catch {
      /* ignore missing session */
    }
  }
})
</script>

<template>
  <div class="desk">
    <header class="head">
      <div>
        <h2>接待台</h2>
        <p>
          排队 {{ counts.queued }} · 我的 {{ counts.mine }} · 未读
          {{ desk.unreadTotal }}
          <span v-if="notice" class="notice">{{ notice }}</span>
        </p>
      </div>
      <div class="head-actions">
        <button class="btn btn-accent" type="button" :disabled="!desk.queue.length" @click="desk.takeNext()">
          接下一位
        </button>
        <button class="btn btn-ghost" type="button" @click="desk.refreshAll()">刷新</button>
      </div>
    </header>

    <div class="toolbar">
      <div class="filters">
        <button
          v-for="f in [
            ['all', '进行中', counts.all],
            ['queued', '排队', counts.queued],
            ['mine', '我的', counts.mine],
            ['agent', '助手中', counts.agent],
            ['human', '接待中', counts.human],
            ['closed', '已结束', counts.closed],
          ] as const"
          :key="f[0]"
          class="btn btn-ghost"
          :class="{ on: filter === f[0] }"
          type="button"
          @click="filter = f[0]"
        >
          {{ f[1] }}
          <em>{{ f[2] }}</em>
        </button>
      </div>
      <div class="search-row">
        <select v-model="skillFilter" class="field skill">
          <option value="all">全部技能</option>
          <option value="billing">账单</option>
          <option value="product">产品</option>
          <option value="technical">技术</option>
          <option value="general">综合</option>
        </select>
        <input v-model="query" class="field" placeholder="搜索用户 / 摘要 / 消息" />
      </div>
    </div>

    <div class="board">
      <section class="col list">
        <h3>会话 {{ filtered.length }}</h3>
        <button
          v-for="s in filtered"
          :key="s.id"
          class="sess"
          :class="{ active: desk.activeId === s.id, unread: (desk.unread[s.id] || 0) > 0 }"
          type="button"
          @click="open(s.id)"
        >
          <div class="row">
            <strong>{{ s.userName }}</strong>
            <span class="chip" :class="{ warn: s.stage === 'queued', ok: s.stage === 'human' }">
              {{ stageLabel[s.stage] || s.stage }}
            </span>
          </div>
          <p>{{ preview(s.id, s.summary) }}</p>
          <div class="row meta">
            <span>{{ skillLabel[s.skill] || s.skill }}</span>
            <span>
              <template v-if="desk.unread[s.id]">未读 {{ desk.unread[s.id] }} · </template>
              {{ formatTime(s.updatedAt) }}
            </span>
          </div>
        </button>
        <p v-if="!filtered.length" class="empty">暂无匹配会话</p>
      </section>

      <section class="col chat">
        <template v-if="desk.active">
          <header class="chat-head">
            <div>
              <h3>{{ desk.active.userName }}</h3>
              <p>
                {{ stageLabel[desk.active.stage] }} ·
                {{ skillLabel[desk.active.skill] || desk.active.skill }} ·
                {{ desk.active.csName || '未分配' }}
                <template v-if="desk.typingBySession[desk.active.id]"> · 对方正在输入</template>
              </p>
            </div>
            <div class="actions">
              <button
                v-if="desk.active.stage === 'queued' || desk.active.stage === 'agent'"
                class="btn btn-accent"
                type="button"
                @click="take(desk.active.id)"
              >
                接入
              </button>
              <button
                v-else-if="
                  desk.active.stage === 'human' && desk.active.csId !== desk.currentCsId
                "
                class="btn btn-accent"
                type="button"
                @click="takeActive"
              >
                接管
              </button>
              <button
                class="btn btn-ghost"
                type="button"
                :disabled="desk.active.stage === 'closed'"
                @click="desk.closeActive()"
              >
                结束
              </button>
            </div>
          </header>

          <div ref="listEl" class="msgs">
            <article
              v-for="m in desk.activeMessages"
              :key="m.id"
              class="bubble"
              :class="m.fromRole"
            >
              <header>
                <strong>{{ m.fromName }}</strong>
                <span>{{ formatTime(m.ts) }}</span>
              </header>
              <p>{{ m.content }}</p>
            </article>
          </div>

          <div class="composer-tools">
            <button class="btn btn-ghost" type="button" @click="showQuick = !showQuick">常用语</button>
            <button class="btn btn-ghost" type="button" @click="showKb = !showKb">查知识库</button>
            <span v-if="replyHint" class="hint">{{ replyHint }}</span>
            <span v-if="desk.lastError" class="hint">{{ desk.lastError }}</span>
          </div>

          <div v-if="showQuick" class="quick">
            <button
              v-for="(q, i) in quickReplies"
              :key="i"
              type="button"
              @click="insertQuick(q)"
            >
              {{ q }}
            </button>
          </div>

          <div v-if="showKb" class="kb-box">
            <form class="kb-search" @submit.prevent="searchKb">
              <input v-model="kbQ" class="field" placeholder="检索知识库…" />
              <button class="btn btn-primary" type="submit">检索</button>
            </form>
            <button
              v-for="h in kbHits"
              :key="h.doc.id"
              type="button"
              class="kb-hit"
              @click="useKbSnippet(h)"
            >
              <strong>{{ h.doc.title }}</strong>
              <span>{{ h.snippet }}</span>
            </button>
          </div>

          <footer class="composer">
            <textarea
              v-model="draft"
              class="field"
              rows="3"
              placeholder="回复用户…（Enter 发送，Shift+Enter 换行）"
              :disabled="!canReply"
              @keydown.enter.exact.prevent="send"
              @input="desk.sendTyping()"
            />
            <button class="btn btn-primary" type="button" :disabled="!canReply" @click="send">
              发送
            </button>
          </footer>
        </template>
        <div v-else class="placeholder">选择左侧会话开始接待</div>
      </section>

      <section class="col side">
        <template v-if="desk.active">
          <h3>会话上下文</h3>
          <div class="ctx">
            <div class="kv"><span>用户</span><strong>{{ desk.active.userName }}</strong></div>
            <div class="kv"><span>状态</span><strong>{{ stageLabel[desk.active.stage] }}</strong></div>
            <div class="kv"><span>消息数</span><strong>{{ desk.active.messageCount }}</strong></div>
            <div class="kv"><span>创建时间</span><strong>{{ formatTime(desk.active.createdAt) }}</strong></div>
            <label class="meta-label">
              留资姓名
              <input v-model="leadNameDraft" class="field" maxlength="64" placeholder="用户真实姓名" />
            </label>
            <label class="meta-label">
              手机号
              <input
                v-model="phoneDraft"
                class="field"
                maxlength="20"
                inputmode="tel"
                placeholder="录入回访号码"
              />
            </label>
            <label class="meta-label">
              地址
              <input v-model="addressDraft" class="field" maxlength="200" placeholder="当前地址（可选）" />
            </label>
            <button class="btn btn-primary" type="button" :disabled="savingLead" @click="saveLeadInfo">
              保存用户信息
            </button>
            <div class="kv"><span>IP</span><strong>{{ desk.active.clientIp || '—' }}</strong></div>
            <div class="kv">
              <span>坐标</span>
              <strong>
                <template v-if="desk.active.userLat || desk.active.userLng">
                  {{ desk.active.userLat }}, {{ desk.active.userLng }}
                </template>
                <template v-else>—</template>
              </strong>
            </div>
            <label class="meta-label">
              客服分组
              <select
                class="field"
                :value="desk.active.groupId || desk.active.skill"
                @change="changeSkill(($event.target as HTMLSelectElement).value)"
              >
                <option value="billing">账单组</option>
                <option value="product">产品组</option>
                <option value="technical">技术组</option>
                <option value="general">综合组</option>
              </select>
            </label>
            <label class="meta-label">
              接待摘要
              <textarea v-model="summaryDraft" class="field" rows="3" placeholder="记录用户诉求…" />
            </label>
            <button class="btn btn-primary" type="button" :disabled="savingMeta" @click="saveSummary">
              保存摘要
            </button>

            <label v-if="desk.active.stage === 'human'" class="meta-label">
              转接给同组坐席
              <select v-model="transferTo" class="field">
                <option value="">选择在线组员</option>
                <option v-for="a in onlineAgents" :key="a.id" :value="a.id">
                  {{ a.name }}（{{ skillLabel[a.groupId || a.skill] || a.groupId }} {{ a.load }}/{{ a.maxLoad }}）
                </option>
              </select>
            </label>
            <p v-if="desk.active.stage === 'human' && !onlineAgents.length" class="hint">
              当前分组暂无其他在线组员可转接
            </p>
            <button
              v-if="desk.active.stage === 'human'"
              class="btn btn-ghost"
              type="button"
              :disabled="!transferTo"
              @click="doTransfer"
            >
              确认转接
            </button>
          </div>
        </template>

        <h3 class="mt">排队 {{ desk.queue.length }}</h3>
        <button
          v-for="q in desk.queue"
          :key="q.id"
          class="sess"
          type="button"
          @click="take(q.id)"
        >
          <div class="row">
            <strong>{{ q.userName }}</strong>
            <span class="chip warn">接入</span>
          </div>
          <p>{{ q.summary || skillLabel[q.skill] }}</p>
        </button>
        <p v-if="!desk.queue.length" class="empty small">当前无排队</p>

        <h3 class="mt">本组坐席</h3>
        <div
          v-for="a in desk.visibleAgents"
          :key="a.id"
          class="agent"
          :class="{ me: a.id === desk.currentCsId }"
        >
          <div>
            <strong>{{ a.name }}</strong>
            <p>{{ skillLabel[a.groupId || a.skill] || a.groupId }} · 负载 {{ a.load }}/{{ a.maxLoad }}</p>
          </div>
          <span class="chip" :class="{ ok: a.online }">{{ a.online ? '在线' : '离线' }}</span>
        </div>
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

.notice {
  margin-left: 0.6rem;
  color: var(--amber-deep);
}

.head-actions {
  display: flex;
  gap: 0.45rem;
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
}

.filters .on {
  background: rgba(11, 61, 74, 0.1);
  border-color: transparent;
}

.filters em {
  font-style: normal;
  margin-left: 0.25rem;
  color: var(--amber-deep);
}

.search-row {
  display: flex;
  gap: 0.45rem;
  min-width: min(420px, 100%);
}

.skill {
  width: 120px;
  flex: 0 0 auto;
}

.desk {
  display: flex;
  flex-direction: column;
  min-height: 0;
  height: 100%;
  max-height: calc(100dvh - 2rem);
}

.board {
  display: grid;
  grid-template-columns: 280px minmax(0, 1fr) 280px;
  gap: 0.85rem;
  flex: 1;
  min-height: 0;
}

.col {
  background: rgba(255, 250, 243, 0.7);
  border: 1px solid var(--line);
  border-radius: var(--radius);
  padding: 0.85rem;
  min-height: 0;
  max-height: 100%;
  display: flex;
  flex-direction: column;
  overflow: hidden;
}

.col h3 {
  margin: 0 0 0.75rem;
  font-size: 0.95rem;
  color: var(--ink);
}

.mt {
  margin-top: 1rem !important;
}

.list,
.side {
  overflow: auto;
}

.sess {
  width: 100%;
  text-align: left;
  border: 1px solid transparent;
  background: transparent;
  border-radius: 12px;
  padding: 0.7rem;
  cursor: pointer;
  margin-bottom: 0.35rem;
}

.sess:hover,
.sess.active {
  background: rgba(11, 61, 74, 0.06);
  border-color: var(--line);
}

.sess.unread {
  box-shadow: inset 3px 0 0 var(--amber);
}

.sess .row {
  display: flex;
  justify-content: space-between;
  gap: 0.5rem;
  align-items: center;
}

.sess p {
  margin: 0.35rem 0;
  color: var(--muted);
  font-size: 0.85rem;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.meta {
  color: var(--muted);
  font-size: 0.75rem;
}

.empty,
.placeholder {
  color: var(--muted);
  text-align: center;
  margin: auto;
  padding: 1rem;
}

.empty.small {
  margin: 0.25rem 0 0.75rem;
  padding: 0.25rem;
  font-size: 0.85rem;
}

.chat-head {
  display: flex;
  justify-content: space-between;
  gap: 0.75rem;
  padding-bottom: 0.75rem;
  border-bottom: 1px solid var(--line);
}

.chat-head h3 {
  margin: 0;
}

.chat-head p {
  margin: 0.25rem 0 0;
  color: var(--muted);
  font-size: 0.85rem;
}

.actions {
  display: flex;
  gap: 0.4rem;
  flex-shrink: 0;
}

.msgs {
  flex: 1;
  overflow: auto;
  display: flex;
  flex-direction: column;
  gap: 0.65rem;
  padding: 0.85rem 0;
}

.bubble {
  max-width: 85%;
  padding: 0.65rem 0.8rem;
  border-radius: 14px;
  background: #fff;
  border: 1px solid var(--line);
  white-space: pre-wrap;
  word-break: break-word;
}

.bubble header {
  display: flex;
  justify-content: space-between;
  gap: 0.5rem;
  font-size: 0.72rem;
  color: var(--muted);
  margin-bottom: 0.25rem;
  flex-wrap: wrap;
}

.bubble p {
  margin: 0;
  line-height: 1.5;
}

.bubble.user {
  align-self: flex-start;
  background: #eef5f6;
}

.bubble.cs {
  align-self: flex-end;
  background: var(--ink);
  color: var(--sand);
  border-color: transparent;
}

.bubble.cs header {
  color: rgba(243, 237, 226, 0.7);
}

.bubble.agent {
  align-self: flex-start;
}

.bubble.system {
  align-self: center;
  background: transparent;
  border-style: dashed;
  color: var(--muted);
}

.composer-tools {
  display: flex;
  flex-wrap: wrap;
  gap: 0.4rem;
  align-items: center;
  margin-bottom: 0.45rem;
}

.composer-tools .hint {
  color: var(--muted);
  font-size: 0.8rem;
}

.quick,
.kb-box {
  display: grid;
  gap: 0.35rem;
  margin-bottom: 0.55rem;
  max-height: 140px;
  overflow: auto;
}

.quick button,
.kb-hit {
  text-align: left;
  border: 1px solid var(--line);
  background: rgba(255, 255, 255, 0.8);
  border-radius: 10px;
  padding: 0.55rem 0.7rem;
  cursor: pointer;
  color: var(--text);
}

.kb-search {
  display: grid;
  grid-template-columns: 1fr auto;
  gap: 0.4rem;
}

.kb-hit {
  display: grid;
  gap: 0.2rem;
}

.kb-hit span {
  color: var(--muted);
  font-size: 0.8rem;
}

.composer {
  display: grid;
  grid-template-columns: 1fr auto;
  gap: 0.5rem;
  align-items: end;
}

.ctx {
  display: grid;
  gap: 0.55rem;
  margin-bottom: 0.75rem;
}

.kv {
  display: flex;
  justify-content: space-between;
  gap: 0.5rem;
  font-size: 0.88rem;
}

.kv span {
  color: var(--muted);
}

.meta-label {
  display: grid;
  gap: 0.3rem;
  font-size: 0.85rem;
  color: var(--ink);
}

.agent {
  display: flex;
  justify-content: space-between;
  gap: 0.5rem;
  align-items: center;
  padding: 0.55rem 0;
  border-bottom: 1px solid var(--line);
}

.agent.me {
  background: rgba(232, 146, 74, 0.1);
  margin: 0 -0.35rem;
  padding: 0.55rem 0.35rem;
  border-radius: 10px;
}

.agent p {
  margin: 0.2rem 0 0;
  color: var(--muted);
  font-size: 0.8rem;
}

@media (max-width: 1100px) {
  .board {
    grid-template-columns: 1fr;
  }
}
</style>
