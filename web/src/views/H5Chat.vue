<script setup lang="ts">
import { computed, nextTick, onUnmounted, ref } from 'vue'
import { api } from '../lib/api'
import { config } from '../lib/config'
import { ImSocket } from '../lib/ws'
import type { ChatMessage, Envelope, Session } from '../lib/types'

const userName = ref(localStorage.getItem('csdesk_user_name') || '')
const leadName = ref(localStorage.getItem('csdesk_lead_name') || '')
const phone = ref(localStorage.getItem('csdesk_phone') || '')
const address = ref(localStorage.getItem('csdesk_address') || '')
const userLat = ref(Number(localStorage.getItem('csdesk_user_lat') || 0))
const userLng = ref(Number(localStorage.getItem('csdesk_user_lng') || 0))
const geoHint = ref('')
const started = ref(false)
const draft = ref('')
const session = ref<Session | null>(null)
const messages = ref<ChatMessage[]>([])
const connected = ref(false)
const typing = ref(false)
const suggestCS = ref(false)
const listEl = ref<HTMLElement | null>(null)
const connecting = ref(false)
const leadSaving = ref(false)
const leadNotice = ref('')
const showLeadCard = ref(true)
/** ads = 广告页表单；chat = 聊天中卡片 / 自动识别 */
const leadSource = ref<'ads' | 'chat'>('ads')

let sock: ImSocket | null = null
let userId = localStorage.getItem('csdesk_user_id') || ''

const stageLabel = computed(() => {
  switch (session.value?.stage) {
    case 'agent':
      return '智能助手接待中'
    case 'queued':
      return '就近客服排队中'
    case 'human':
      return `顾问 ${session.value.csName || ''} 接入中`
    case 'closed':
      return '会话已结束'
    default:
      return '准备接入'
  }
})

const leadComplete = computed(() => {
  const s = session.value
  if (s?.phone && s?.leadName && s?.address) return true
  return Boolean(phone.value.trim() && (leadName.value.trim() || userName.value.trim()) && address.value.trim())
})

function scrollBottom() {
  nextTick(() => {
    if (listEl.value) listEl.value.scrollTop = listEl.value.scrollHeight
  })
}

function upsertMessage(msg: ChatMessage) {
  const i = messages.value.findIndex((m) => m.id === msg.id)
  if (i >= 0) messages.value[i] = msg
  else messages.value.push(msg)
  scrollBottom()
}

function onEnvelope(env: Envelope) {
  if (env.type === 'session' && env.meta) {
    const next = env.meta.session as Session
    session.value = next
    if (Array.isArray(env.meta.messages)) {
      messages.value = env.meta.messages as ChatMessage[]
    }
    if (next.phone) phone.value = next.phone
    if (next.leadName) {
      leadName.value = next.leadName
      userName.value = next.leadName
    }
    if (next.address) address.value = next.address
    showLeadCard.value = !leadComplete.value
    // 首进会话时把广告页表单写入留资；后续自动识别只同步本地展示
    if (Array.isArray(env.meta.messages) && leadSource.value === 'ads') {
      void syncLead('ads')
    }
    scrollBottom()
    return
  }
  if (env.type === 'typing') {
    typing.value = true
    if (env.fromRole === 'cs') {
      setTimeout(() => (typing.value = false), 1500)
    }
    return
  }
  if (env.type === 'chat' || env.type === 'agent_reply' || env.type === 'system') {
    if (env.type === 'agent_reply') typing.value = false
    upsertMessage({
      id: env.id,
      sessionId: env.sessionId || '',
      from: env.from || '',
      fromRole: (env.fromRole as ChatMessage['fromRole']) || 'system',
      fromName: env.fromName || '',
      content: env.content || '',
      ts: env.ts,
      source: (env.meta?.source as string) || undefined,
    })
    if (env.type === 'agent_reply') {
      suggestCS.value = Boolean(env.meta?.suggestCS)
      if (session.value && env.meta?.skill) {
        session.value = { ...session.value, skill: String(env.meta.skill) }
      }
      if (!leadComplete.value) showLeadCard.value = true
    }
    if (env.meta?.stage && session.value) {
      session.value = { ...session.value, stage: env.meta.stage as Session['stage'] }
    }
    if (env.meta?.session) {
      session.value = env.meta.session as Session
    }
  }
  if (env.type === 'assign' && env.meta?.session) {
    session.value = env.meta.session as Session
    if (env.meta.message) upsertMessage(env.meta.message as ChatMessage)
  }
}

function sourceLabel(source?: string) {
  switch (source) {
    case 'llm':
      return 'AI 大模型'
    case 'rag':
      return '知识库'
    case 'system':
      return '系统'
    case 'fallback':
      return '待补充'
    default:
      return ''
  }
}

function requestGeo() {
  geoHint.value = ''
  if (!navigator.geolocation) {
    geoHint.value = '当前浏览器不支持定位，请手动填写地址'
    return
  }
  navigator.geolocation.getCurrentPosition(
    (pos) => {
      userLat.value = pos.coords.latitude
      userLng.value = pos.coords.longitude
      localStorage.setItem('csdesk_user_lat', String(userLat.value))
      localStorage.setItem('csdesk_user_lng', String(userLng.value))
      geoHint.value = `已获取定位 ${userLat.value.toFixed(4)}, ${userLng.value.toFixed(4)}`
      void syncLead()
    },
    () => {
      geoHint.value = '定位失败，可手动填写地址用于就近分配'
    },
    { enableHighAccuracy: true, timeout: 8000 },
  )
}

async function syncLead(sourceOverride?: 'ads' | 'chat') {
  if (!session.value) return
  const name = (leadName.value || userName.value).trim()
  const phoneVal = phone.value.trim()
  const addressVal = address.value.trim()
  if (!name && !phoneVal && !addressVal) return
  const source = sourceOverride || leadSource.value
  try {
    leadSaving.value = true
    const updated = await api.submitLead(session.value.id, {
      leadName: name,
      phone: phoneVal,
      address: addressVal,
      userLat: userLat.value || undefined,
      userLng: userLng.value || undefined,
      userId,
      source,
    })
    session.value = updated
    localStorage.setItem('csdesk_lead_name', name)
    localStorage.setItem('csdesk_phone', phoneVal)
    localStorage.setItem('csdesk_address', addressVal)
    leadNotice.value =
      source === 'ads'
        ? leadComplete.value
          ? '广告页留资已提交'
          : '广告页留资已保存，可继续补全'
        : leadComplete.value
          ? '聊天留资已提交'
          : '已保存，请继续补全'
    if (leadComplete.value) showLeadCard.value = false
  } catch (e) {
    leadNotice.value = e instanceof Error ? e.message : '留资提交失败'
  } finally {
    leadSaving.value = false
  }
}

function submitChatLead() {
  leadSource.value = 'chat'
  void syncLead('chat')
}

function startChat() {
  const name = (leadName.value || userName.value).trim() || '访客'
  userName.value = name
  leadName.value = leadName.value.trim() || name
  // 进线前填写的表单视为广告页留资
  leadSource.value = 'ads'
  localStorage.setItem('csdesk_user_name', name)
  localStorage.setItem('csdesk_lead_name', leadName.value)
  localStorage.setItem('csdesk_phone', phone.value.trim())
  localStorage.setItem('csdesk_address', address.value.trim())
  if (!userId) {
    userId = crypto.randomUUID()
    localStorage.setItem('csdesk_user_id', userId)
  }
  connecting.value = true
  started.value = true
  const url = `${config.wsUrl()}?role=user&userId=${encodeURIComponent(userId)}&userName=${encodeURIComponent(name)}`
  sock = new ImSocket(url)
  sock.on(onEnvelope)
  sock.connect()
  const timer = setInterval(() => {
    connected.value = sock?.status === 'open'
    if (connected.value) {
      clearInterval(timer)
      connecting.value = false
      sock?.send({ type: 'join' })
      requestGeo()
    }
  }, 200)
}

function send() {
  const text = draft.value.trim()
  if (!text || !session.value || session.value.stage === 'closed') return
  if (session.value.stage === 'agent') typing.value = true
  sock?.send({ type: 'chat', sessionId: session.value.id, content: text })
  draft.value = ''
  suggestCS.value = false
  if (!leadComplete.value) showLeadCard.value = true
}

function escalate() {
  if (!session.value) return
  if (!leadComplete.value) {
    showLeadCard.value = true
    leadNotice.value = '转人工前请先留下姓名、手机号与当前地址'
    return
  }
  void syncLead().then(() => {
    sock?.send({
      type: 'escalate',
      sessionId: session.value!.id,
      content: '用户主动转人工',
      meta: { skill: session.value!.skill || 'general' },
    })
    suggestCS.value = false
  })
}

function formatTime(ts: number) {
  return new Date(ts).toLocaleTimeString('zh-CN', { hour: '2-digit', minute: '2-digit' })
}

onUnmounted(() => sock?.close())
</script>

<template>
  <div class="h5">
    <header class="top">
      <div class="brand-wrap">
        <div class="mark" aria-hidden="true" />
        <div>
          <h1>澄听</h1>
          <p>{{ started ? stageLabel : '广告咨询 · 留资后就近分配顾问' }}</p>
        </div>
      </div>
      <span v-if="started" class="dot" :class="{ on: connected }" />
    </header>

    <section v-if="!started" class="landing">
      <div class="hero-copy">
        <p class="eyebrow">广告留资接入</p>
        <h2>告诉我们您在哪里，就近顾问来接。</h2>
        <p class="sub">
          先由助手解答常见问题；转人工时按您的地理位置推送到最近客服组，超时自动级联下一近邻组。
        </p>
      </div>
      <form class="start-form" @submit.prevent="startChat">
        <label>
          姓名
          <input v-model="leadName" class="field" maxlength="40" placeholder="怎么称呼您" />
        </label>
        <label>
          手机号
          <input v-model="phone" class="field" maxlength="20" placeholder="便于顾问回访" />
        </label>
        <label>
          当前地址
          <input v-model="address" class="field" maxlength="120" placeholder="城市 / 小区 / 门店附近" />
        </label>
        <button class="btn btn-ghost" type="button" @click="requestGeo">获取当前位置</button>
        <p v-if="geoHint" class="geo-hint">{{ geoHint }}</p>
        <button class="btn btn-accent start-btn" type="submit">开始咨询</button>
      </form>
    </section>

    <template v-else>
      <div ref="listEl" class="msgs">
        <div v-if="connecting" class="hint">正在连接即时通道…</div>
        <article
          v-for="m in messages"
          :key="m.id"
          class="bubble"
          :class="m.fromRole"
        >
          <header>
            <strong>{{ m.fromName || m.fromRole }}</strong>
            <em v-if="sourceLabel(m.source)">{{ sourceLabel(m.source) }}</em>
            <span>{{ formatTime(m.ts) }}</span>
          </header>
          <p>{{ m.content }}</p>
        </article>
        <div v-if="typing" class="typing">
          {{ session?.stage === 'agent' ? 'AI 正在思考…' : '顾问正在输入…' }}
        </div>
      </div>

      <section v-if="showLeadCard" class="lead-card">
        <header>
          <strong>完善留资</strong>
          <button class="btn btn-ghost" type="button" @click="showLeadCard = false">收起</button>
        </header>
        <label>
          姓名
          <input v-model="leadName" class="field" maxlength="40" />
        </label>
        <label>
          手机号
          <input v-model="phone" class="field" maxlength="20" />
        </label>
        <label>
          当前地址
          <input v-model="address" class="field" maxlength="120" />
        </label>
        <div class="lead-actions">
          <button class="btn btn-ghost" type="button" @click="requestGeo">定位</button>
          <button class="btn btn-primary" type="button" :disabled="leadSaving" @click="submitChatLead">
            {{ leadSaving ? '提交中…' : '提交聊天留资' }}
          </button>
        </div>
        <p v-if="leadNotice || geoHint" class="geo-hint">{{ leadNotice || geoHint }}</p>
      </section>

      <div v-if="suggestCS && session?.stage === 'agent'" class="suggest">
        <span>需要人工协助？</span>
        <button class="btn btn-accent" type="button" @click="escalate">转人工客服</button>
      </div>

      <footer class="composer">
        <button
          class="btn btn-ghost handoff"
          type="button"
          :disabled="session?.stage !== 'agent'"
          @click="escalate"
        >
          转人工
        </button>
        <button
          v-if="!leadComplete"
          class="btn btn-ghost"
          type="button"
          @click="showLeadCard = true"
        >
          留资
        </button>
        <input
          v-model="draft"
          class="field"
          :disabled="session?.stage === 'closed'"
          placeholder="描述您的问题…"
          @keydown.enter.prevent="send"
        />
        <button class="btn btn-primary" type="button" @click="send">发送</button>
      </footer>
    </template>
  </div>
</template>

<style scoped>
.h5 {
  min-height: 100dvh;
  max-width: 480px;
  margin: 0 auto;
  display: flex;
  flex-direction: column;
  padding: 1rem 1rem 1.25rem;
}

.top {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 0.75rem;
  animation: rise-in 0.45s ease both;
}

.brand-wrap {
  display: flex;
  gap: 0.75rem;
  align-items: center;
}

.mark {
  width: 42px;
  height: 42px;
  border-radius: 14px;
  background:
    radial-gradient(circle at 30% 30%, #f3ede2 0 28%, transparent 29%),
    linear-gradient(145deg, var(--ink) 0%, var(--ink-soft) 100%);
  box-shadow: 0 10px 24px rgba(11, 61, 74, 0.25);
  animation: float-soft 4s ease-in-out infinite;
}

.top h1 {
  margin: 0;
  font-family: var(--font-serif);
  font-size: 1.55rem;
  letter-spacing: 0.04em;
  color: var(--ink);
}

.top p {
  margin: 0.1rem 0 0;
  color: var(--muted);
  font-size: 0.82rem;
}

.dot {
  width: 10px;
  height: 10px;
  border-radius: 50%;
  background: #b7c4c8;
}

.dot.on {
  background: var(--ok);
  animation: pulse-dot 1.6s ease-in-out infinite;
}

.landing {
  flex: 1;
  display: flex;
  flex-direction: column;
  justify-content: center;
  gap: 1.5rem;
  padding: 1.75rem 0 1rem;
  animation: rise-in 0.55s ease 0.05s both;
}

.eyebrow {
  margin: 0 0 0.6rem;
  color: var(--amber-deep);
  font-weight: 600;
  letter-spacing: 0.08em;
  font-size: 0.78rem;
  text-transform: uppercase;
}

.hero-copy h2 {
  margin: 0;
  font-family: var(--font-serif);
  font-size: clamp(1.8rem, 6vw, 2.3rem);
  line-height: 1.25;
  color: var(--ink);
}

.sub {
  margin: 0.75rem 0 0;
  color: var(--muted);
  line-height: 1.6;
}

.start-form {
  display: grid;
  gap: 0.75rem;
}

.start-form label,
.lead-card label {
  display: grid;
  gap: 0.35rem;
  font-size: 0.9rem;
  color: var(--muted);
}

.start-btn {
  margin-top: 0.35rem;
}

.geo-hint {
  margin: 0;
  color: var(--muted);
  font-size: 0.82rem;
}

.msgs {
  flex: 1;
  overflow: auto;
  display: flex;
  flex-direction: column;
  gap: 0.75rem;
  padding: 1rem 0;
}

.hint,
.typing {
  color: var(--muted);
  font-size: 0.85rem;
}

.bubble {
  max-width: 88%;
  padding: 0.7rem 0.85rem;
  border-radius: 16px;
  background: rgba(255, 250, 243, 0.92);
  border: 1px solid var(--line);
}

.bubble.user {
  align-self: flex-end;
  background: rgba(11, 61, 74, 0.92);
  color: #f7f3ea;
  border-color: transparent;
}

.bubble.cs,
.bubble.agent,
.bubble.system {
  align-self: flex-start;
}

.bubble header {
  display: flex;
  gap: 0.45rem;
  align-items: baseline;
  margin-bottom: 0.25rem;
  font-size: 0.75rem;
  opacity: 0.8;
}

.bubble p {
  margin: 0;
  white-space: pre-wrap;
  line-height: 1.5;
}

.lead-card {
  display: grid;
  gap: 0.55rem;
  padding: 0.85rem;
  margin-bottom: 0.55rem;
  border-radius: 16px;
  background: rgba(232, 146, 74, 0.12);
  border: 1px solid rgba(232, 146, 74, 0.28);
}

.lead-card header {
  display: flex;
  justify-content: space-between;
  align-items: center;
}

.lead-actions {
  display: flex;
  gap: 0.45rem;
  justify-content: flex-end;
}

.suggest {
  display: flex;
  justify-content: space-between;
  gap: 0.75rem;
  align-items: center;
  padding: 0.65rem 0.75rem;
  margin-bottom: 0.55rem;
  border-radius: 14px;
  background: rgba(11, 61, 74, 0.08);
}

.composer {
  display: grid;
  grid-template-columns: auto auto 1fr auto;
  gap: 0.45rem;
  align-items: center;
}

.handoff {
  white-space: nowrap;
}

@media (max-width: 420px) {
  .composer {
    grid-template-columns: 1fr 1fr;
  }
  .composer .field {
    grid-column: 1 / -1;
  }
}
</style>
