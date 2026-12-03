<script setup lang="ts">
import { computed, nextTick, ref, watch } from 'vue'
import { useDeskStore } from '../../stores/desk'

const desk = useDeskStore()
const draft = ref('')
const listEl = ref<HTMLElement | null>(null)
const filter = ref<'all' | 'queued' | 'human' | 'agent'>('all')

const filtered = computed(() => {
  if (filter.value === 'all') return desk.sessions.filter((s) => s.stage !== 'closed')
  return desk.sessions.filter((s) => s.stage === filter.value)
})

const skillLabel: Record<string, string> = {
  billing: '账单',
  product: '产品',
  technical: '技术',
  general: '综合',
}

watch(
  () => desk.activeMessages.length,
  async () => {
    await nextTick()
    if (listEl.value) listEl.value.scrollTop = listEl.value.scrollHeight
  },
)

function open(id: string) {
  desk.openSession(id)
}

function send() {
  const text = draft.value.trim()
  if (!text) return
  desk.sendChat(text)
  draft.value = ''
}

function take(sessionId: string) {
  const csId = localStorage.getItem('csdesk_cs_id') || ''
  desk.assign(sessionId, csId)
  desk.openSession(sessionId)
}

function formatTime(ts: number) {
  return new Date(ts).toLocaleString('zh-CN', {
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
  })
}
</script>

<template>
  <div class="desk">
    <header class="head">
      <div>
        <h2>接待台</h2>
        <p>先由智能助手处理，再按技能组接入人工。</p>
      </div>
      <div class="filters">
        <button
          v-for="f in [
            ['all', '全部'],
            ['queued', '排队'],
            ['human', '接待中'],
            ['agent', '助手中'],
          ] as const"
          :key="f[0]"
          class="btn btn-ghost"
          :class="{ on: filter === f[0] }"
          type="button"
          @click="filter = f[0]"
        >
          {{ f[1] }}
        </button>
      </div>
    </header>

    <div class="board">
      <section class="col list">
        <h3>会话 {{ filtered.length }}</h3>
        <button
          v-for="s in filtered"
          :key="s.id"
          class="sess"
          :class="{ active: desk.activeId === s.id }"
          type="button"
          @click="open(s.id)"
        >
          <div class="row">
            <strong>{{ s.userName }}</strong>
            <span class="chip" :class="{ warn: s.stage === 'queued', ok: s.stage === 'human' }">
              {{ s.stage }}
            </span>
          </div>
          <p>{{ s.summary || '暂无摘要' }}</p>
          <div class="row meta">
            <span>{{ skillLabel[s.skill] || s.skill }}</span>
            <span>{{ formatTime(s.updatedAt) }}</span>
          </div>
        </button>
        <p v-if="!filtered.length" class="empty">暂无会话。请让用户从 H5 接入。</p>
      </section>

      <section class="col chat">
        <template v-if="desk.active">
          <header class="chat-head">
            <div>
              <h3>{{ desk.active.userName }}</h3>
              <p>
                {{ skillLabel[desk.active.skill] || desk.active.skill }} ·
                {{ desk.active.csName || '未分配客服' }}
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

          <footer class="composer">
            <textarea
              v-model="draft"
              class="field"
              rows="2"
              placeholder="回复用户…"
              :disabled="desk.active.stage !== 'human'"
              @keydown.enter.exact.prevent="send"
            />
            <button
              class="btn btn-primary"
              type="button"
              :disabled="desk.active.stage !== 'human'"
              @click="send"
            >
              发送
            </button>
          </footer>
        </template>
        <div v-else class="placeholder">选择左侧会话开始接待</div>
      </section>

      <section class="col side">
        <h3>排队 {{ desk.queue.length }}</h3>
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

        <h3 class="mt">坐席</h3>
        <div v-for="a in desk.agents" :key="a.id" class="agent">
          <div>
            <strong>{{ a.name }}</strong>
            <p>{{ skillLabel[a.skill] }} · 负载 {{ a.load }}/{{ a.maxLoad }}</p>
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

.filters {
  display: flex;
  flex-wrap: wrap;
  gap: 0.35rem;
}

.filters .on {
  background: rgba(11, 61, 74, 0.1);
  border-color: transparent;
}

.board {
  display: grid;
  grid-template-columns: 260px 1fr 240px;
  gap: 0.85rem;
  min-height: calc(100dvh - 140px);
}

.col {
  background: rgba(255, 250, 243, 0.7);
  border: 1px solid var(--line);
  border-radius: var(--radius);
  padding: 0.85rem;
  min-height: 0;
  display: flex;
  flex-direction: column;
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

.bubble header strong,
.bubble header span {
  min-width: 0;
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

.composer {
  display: grid;
  grid-template-columns: 1fr auto;
  gap: 0.5rem;
  align-items: end;
}

.agent {
  display: flex;
  justify-content: space-between;
  gap: 0.5rem;
  align-items: center;
  padding: 0.55rem 0;
  border-bottom: 1px solid var(--line);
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
