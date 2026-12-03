import { defineStore } from 'pinia'
import { api } from '../lib/api'
import type { CSAgent, ChatMessage, Envelope, Session } from '../lib/types'
import type { ImSocket } from '../lib/ws'

export const useDeskStore = defineStore('desk', {
  state: () => ({
    sessions: [] as Session[],
    queue: [] as Session[],
    agents: [] as CSAgent[],
    activeId: '' as string,
    messages: {} as Record<string, ChatMessage[]>,
    lastPreview: {} as Record<string, string>,
    unread: {} as Record<string, number>,
    typingBySession: {} as Record<string, boolean>,
    currentCsId: (localStorage.getItem('csdesk_cs_id') || '') as string,
    sock: null as ImSocket | null,
    connected: false,
  }),
  getters: {
    active(state) {
      return state.sessions.find((s) => s.id === state.activeId) || null
    },
    activeMessages(state) {
      return state.messages[state.activeId] || []
    },
    mySessions(state) {
      return state.sessions.filter(
        (s) => s.csId === state.currentCsId && s.stage === 'human',
      )
    },
    queuedCount(state) {
      return state.queue.length
    },
    unreadTotal(state) {
      return Object.values(state.unread).reduce((a, b) => a + b, 0)
    },
  },
  actions: {
    setCurrentCs(id: string) {
      this.currentCsId = id
      localStorage.setItem('csdesk_cs_id', id)
    },
    bindSocket(sock: ImSocket) {
      this.sock = sock
      sock.on((env) => this.onEnvelope(env))
    },
    async refreshAll() {
      const [sessions, queue, agents] = await Promise.all([
        api.sessions(),
        api.queue(),
        api.cs(),
      ])
      this.sessions = sessions.sort((a, b) => b.updatedAt - a.updatedAt)
      this.queue = queue
      this.agents = agents
      for (const s of sessions) {
        if (!this.messages[s.id]) continue
        const msgs = this.messages[s.id]
        if (msgs.length) {
          this.lastPreview[s.id] = msgs[msgs.length - 1].content
        }
      }
    },
    async openSession(id: string) {
      this.activeId = id
      this.unread[id] = 0
      const data = await api.session(id)
      this.messages[id] = data.messages
      if (data.messages.length) {
        this.lastPreview[id] = data.messages[data.messages.length - 1].content
      }
      const idx = this.sessions.findIndex((s) => s.id === id)
      if (idx >= 0) this.sessions[idx] = data.session
      else this.sessions.unshift(data.session)
    },
    sendChat(content: string) {
      if (!this.activeId || !this.sock) return
      this.sock.send({ type: 'chat', sessionId: this.activeId, content })
      this.sock.send({ type: 'typing', sessionId: this.activeId })
    },
    sendTyping() {
      if (!this.activeId || !this.sock) return
      this.sock.send({ type: 'typing', sessionId: this.activeId })
    },
    assign(sessionId: string, csId?: string) {
      const id = csId || this.currentCsId
      if (!id) return
      this.sock?.send({ type: 'assign', sessionId, meta: { csId: id } })
    },
    async transfer(sessionId: string, csId: string) {
      await api.assign(sessionId, csId)
      this.assign(sessionId, csId)
      await this.refreshAll()
      if (this.activeId === sessionId) await this.openSession(sessionId)
    },
    async updateActiveMeta(body: { summary?: string; skill?: string; tags?: string[] }) {
      if (!this.activeId) return
      const sess = await api.updateSession(this.activeId, body)
      this.upsertSession(sess)
    },
    async closeActive() {
      if (!this.activeId) return
      await api.close(this.activeId)
      await this.refreshAll()
      await this.openSession(this.activeId)
    },
    takeNext() {
      const next = this.queue[0]
      if (!next) return
      this.assign(next.id)
      this.openSession(next.id)
    },
    onEnvelope(env: Envelope) {
      if (env.type === 'session' && env.meta) {
        if (Array.isArray(env.meta.sessions)) this.sessions = env.meta.sessions as Session[]
        if (Array.isArray(env.meta.queue)) this.queue = env.meta.queue as Session[]
        if (Array.isArray(env.meta.agents)) this.agents = env.meta.agents as CSAgent[]
      }
      if (env.type === 'presence' && env.meta) {
        if (Array.isArray(env.meta.agents)) this.agents = env.meta.agents as CSAgent[]
        if (Array.isArray(env.meta.queue)) this.queue = env.meta.queue as Session[]
      }
      if (env.type === 'escalate' && env.meta?.session) {
        const sess = env.meta.session as Session
        this.upsertSession(sess)
        if (Array.isArray(env.meta.queue)) this.queue = env.meta.queue as Session[]
      }
      if (env.type === 'assign' && env.meta?.session) {
        const sess = env.meta.session as Session
        this.upsertSession(sess)
        if (Array.isArray(env.meta.queue)) this.queue = env.meta.queue as Session[]
        if (env.meta.message) this.pushMessage(env.meta.message as ChatMessage)
      }
      if (env.type === 'typing' && env.sessionId && env.fromRole === 'user') {
        this.typingBySession[env.sessionId] = true
        window.setTimeout(() => {
          this.typingBySession[env.sessionId!] = false
        }, 1600)
      }
      if (env.type === 'chat' || env.type === 'agent_reply' || env.type === 'system') {
        this.pushMessage({
          id: env.id,
          sessionId: env.sessionId || '',
          from: env.from || '',
          fromRole: (env.fromRole as ChatMessage['fromRole']) || 'system',
          fromName: env.fromName || '',
          content: env.content || '',
          ts: env.ts,
        })
      }
      if (env.type === 'ack' && env.meta?.message) {
        this.pushMessage(env.meta.message as ChatMessage)
        if (env.meta.session) this.upsertSession(env.meta.session as Session)
      }
    },
    upsertSession(sess: Session) {
      const i = this.sessions.findIndex((s) => s.id === sess.id)
      if (i >= 0) this.sessions[i] = sess
      else this.sessions.unshift(sess)
      this.sessions = [...this.sessions].sort((a, b) => b.updatedAt - a.updatedAt)
    },
    pushMessage(msg: ChatMessage) {
      if (!msg.sessionId) return
      const list = this.messages[msg.sessionId] ? [...this.messages[msg.sessionId]] : []
      const i = list.findIndex((m) => m.id === msg.id)
      if (i >= 0) list[i] = msg
      else list.push(msg)
      this.messages[msg.sessionId] = list
      this.lastPreview[msg.sessionId] = msg.content
      if (msg.sessionId !== this.activeId && msg.fromRole === 'user') {
        this.unread[msg.sessionId] = (this.unread[msg.sessionId] || 0) + 1
      }
      // keep session updatedAt ordering
      const sess = this.sessions.find((s) => s.id === msg.sessionId)
      if (sess) {
        this.upsertSession({ ...sess, updatedAt: msg.ts, messageCount: list.length })
      }
    },
  },
})
