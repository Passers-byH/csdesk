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
    sock: null as ImSocket | null,
  }),
  getters: {
    active(state) {
      return state.sessions.find((s) => s.id === state.activeId) || null
    },
    activeMessages(state) {
      return state.messages[state.activeId] || []
    },
  },
  actions: {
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
    },
    async openSession(id: string) {
      this.activeId = id
      const data = await api.session(id)
      this.messages[id] = data.messages
      const idx = this.sessions.findIndex((s) => s.id === id)
      if (idx >= 0) this.sessions[idx] = data.session
      else this.sessions.unshift(data.session)
    },
    sendChat(content: string) {
      if (!this.activeId || !this.sock) return
      this.sock.send({ type: 'chat', sessionId: this.activeId, content })
    },
    assign(sessionId: string, csId: string) {
      this.sock?.send({ type: 'assign', sessionId, meta: { csId } })
    },
    async closeActive() {
      if (!this.activeId) return
      await api.close(this.activeId)
      await this.refreshAll()
      await this.openSession(this.activeId)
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
    },
  },
})
