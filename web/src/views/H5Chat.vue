<script setup lang="ts">
import { computed, nextTick, onMounted, onUnmounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { config } from '../lib/config'
import { ImSocket } from '../lib/ws'
import type { ChatMessage, Envelope, Session } from '../lib/types'
import { useAuthStore } from '../stores/auth'

const auth = useAuthStore()
const router = useRouter()
const userName = ref(
  auth.user?.displayName || localStorage.getItem('csdesk_user_name') || '',
)
const started = ref(false)
const draft = ref('')
const session = ref<Session | null>(null)
const messages = ref<ChatMessage[]>([])
const connected = ref(false)
const typing = ref(false)
const suggestCS = ref(false)
const listEl = ref<HTMLElement | null>(null)
const connecting = ref(false)

let sock: ImSocket | null = null
let userId = auth.user?.id || localStorage.getItem('csdesk_user_id') || ''

const stageLabel = computed(() => {
  switch (session.value?.stage) {
    case 'agent':
      return '智能助手接待中'
    case 'queued':
      return '排队等待人工'
    case 'human':
      return `客服 ${session.value.csName || ''} 接入中`
    case 'closed':
      return '会话已结束'
    default:
      return '准备接入'
  }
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
    session.value = env.meta.session as Session
    messages.value = (env.meta.messages as ChatMessage[]) || []
    scrollBottom()
    return
  }
  if (env.type === 'chat' || env.type === 'agent_reply' || env.type === 'system') {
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
    }
    if (env.meta?.stage && session.value) {
      session.value = { ...session.value, stage: env.meta.stage as Session['stage'] }
    }
  }
  if (env.type === 'assign' && env.meta?.session) {
    session.value = env.meta.session as Session
    if (env.meta.message) upsertMessage(env.meta.message as ChatMessage)
  }
  if (env.type === 'typing' && env.fromRole === 'cs') {
    typing.value = true
    setTimeout(() => (typing.value = false), 1500)
  }
}

function startChat() {
  if (auth.user) {
    userId = auth.user.id
    userName.value = auth.user.displayName || auth.user.username
  }
  const name = userName.value.trim() || '访客'
  userName.value = name
  localStorage.setItem('csdesk_user_name', name)
  if (!userId) {
    userId = crypto.randomUUID()
    localStorage.setItem('csdesk_user_id', userId)
  } else {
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
    }
  }, 200)
}

function goLogin() {
  router.push('/login')
}

function goRegister() {
  router.push('/register')
}

function logout() {
  auth.logout()
  userId = ''
  userName.value = ''
}

function send() {
  const text = draft.value.trim()
  if (!text || !session.value || session.value.stage === 'closed') return
  sock?.send({ type: 'chat', sessionId: session.value.id, content: text })
  draft.value = ''
  suggestCS.value = false
}

function escalate() {
  if (!session.value) return
  sock?.send({
    type: 'escalate',
    sessionId: session.value.id,
    content: '用户主动转人工',
    meta: { skill: session.value.skill || 'general' },
  })
  suggestCS.value = false
}

function formatTime(ts: number) {
  return new Date(ts).toLocaleTimeString('zh-CN', { hour: '2-digit', minute: '2-digit' })
}

onMounted(() => {
  if (userName.value) {
    // keep landing until user taps start for clearer first viewport
  }
})

onUnmounted(() => sock?.close())
</script>

<template>
  <div class="h5">
    <header class="top">
      <div class="brand-wrap">
        <div class="mark" aria-hidden="true" />
        <div>
          <h1>澄听</h1>
          <p>{{ started ? stageLabel : '在线客服 · 先问助手，再接人工' }}</p>
        </div>
      </div>
      <div class="top-actions">
        <template v-if="auth.isLoggedIn">
          <span class="who">{{ auth.user?.displayName }}</span>
          <button v-if="auth.isCS" class="btn btn-ghost mini" type="button" @click="router.push('/admin')">后台</button>
          <button class="btn btn-ghost mini" type="button" @click="logout">退出</button>
        </template>
        <template v-else>
          <button class="btn btn-ghost mini" type="button" @click="goLogin">登录</button>
          <button class="btn btn-accent mini" type="button" @click="goRegister">注册</button>
        </template>
        <span v-if="started" class="dot" :class="{ on: connected }" />
      </div>
    </header>

    <section v-if="!started" class="landing">
      <div class="hero-copy">
        <p class="eyebrow">CSDesk H5 接入</p>
        <h2>把问题说清楚，我们来接住。</h2>
        <p class="sub">
          智能助手先查知识库处理常见问题；需要专人时再按账单 / 产品 / 技术分流到客服。
        </p>
      </div>
      <form class="start-form" @submit.prevent="startChat">
        <label>
          怎么称呼您
          <input
            v-model="userName"
            class="field"
            maxlength="20"
            placeholder="例如：阿江"
            :disabled="Boolean(auth.user)"
          />
        </label>
        <button class="btn btn-accent start-btn" type="submit">开始咨询</button>
      </form>
    </section>

    <template v-else>
      <div ref="listEl" class="msgs">
        <div v-if="connecting" class="hint">正在连接 gnet 即时通道…</div>
        <article
          v-for="m in messages"
          :key="m.id"
          class="bubble"
          :class="m.fromRole"
        >
          <header>
            <strong>{{ m.fromName || m.fromRole }}</strong>
            <span>{{ formatTime(m.ts) }}</span>
          </header>
          <p>{{ m.content }}</p>
        </article>
        <div v-if="typing" class="typing">客服正在输入…</div>
      </div>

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

.top-actions {
  display: flex;
  align-items: center;
  gap: 0.4rem;
  flex-wrap: wrap;
  justify-content: flex-end;
}

.who {
  color: var(--muted);
  font-size: 0.8rem;
}

.mini {
  padding: 0.4rem 0.7rem;
  font-size: 0.8rem;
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
  color: var(--ink-deep);
  max-width: 12em;
}

.sub {
  margin: 0.9rem 0 0;
  color: var(--muted);
  line-height: 1.6;
}

.start-form {
  display: grid;
  gap: 0.75rem;
  padding: 1rem;
  border-radius: var(--radius);
  background: rgba(255, 250, 243, 0.72);
  border: 1px solid var(--line);
  backdrop-filter: blur(8px);
}

.start-form label {
  display: grid;
  gap: 0.4rem;
  font-size: 0.9rem;
  color: var(--ink);
}

.start-btn {
  width: 100%;
  padding: 0.9rem;
}

.msgs {
  flex: 1;
  overflow: auto;
  margin: 1rem 0;
  padding: 0.25rem 0.15rem 1rem;
  display: flex;
  flex-direction: column;
  gap: 0.75rem;
}

.hint {
  text-align: center;
  color: var(--muted);
  font-size: 0.85rem;
}

.bubble {
  max-width: 88%;
  padding: 0.75rem 0.9rem;
  border-radius: 16px;
  background: var(--paper);
  border: 1px solid var(--line);
  animation: rise-in 0.28s ease both;
  white-space: pre-wrap;
  word-break: break-word;
}

.bubble header {
  display: flex;
  justify-content: space-between;
  gap: 0.75rem;
  margin-bottom: 0.35rem;
  font-size: 0.75rem;
  color: var(--muted);
}

.bubble p {
  margin: 0;
  line-height: 1.55;
}

.bubble.user {
  align-self: flex-end;
  background: var(--ink);
  color: var(--sand);
  border-color: transparent;
}

.bubble.user header {
  color: rgba(243, 237, 226, 0.72);
}

.bubble.agent {
  align-self: flex-start;
  background: linear-gradient(180deg, #fffaf3, #eef5f6);
}

.bubble.cs {
  align-self: flex-start;
  border-color: rgba(232, 146, 74, 0.35);
}

.bubble.system {
  align-self: center;
  max-width: 94%;
  background: transparent;
  border-style: dashed;
  color: var(--muted);
  font-size: 0.9rem;
}

.typing {
  color: var(--muted);
  font-size: 0.82rem;
  padding-left: 0.35rem;
}

.suggest {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 0.75rem;
  padding: 0.7rem 0.85rem;
  margin-bottom: 0.6rem;
  border-radius: 14px;
  background: rgba(232, 146, 74, 0.14);
  animation: rise-in 0.3s ease both;
}

.composer {
  display: grid;
  grid-template-columns: auto 1fr auto;
  gap: 0.5rem;
  align-items: center;
}

.handoff {
  padding: 0.65rem 0.8rem;
  white-space: nowrap;
}

@media (max-width: 420px) {
  .composer {
    grid-template-columns: 1fr auto;
  }
  .handoff {
    grid-column: 1 / -1;
  }
}
</style>
