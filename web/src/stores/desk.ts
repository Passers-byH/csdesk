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
    currentGroupId: (localStorage.getItem('csdesk_group_id') || 'general') as string,
    isAdminViewer: false,
    sock: null as ImSocket | null,
    connected: false,
    lastError: '' as string,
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
    visibleAgents(state) {
      if (state.isAdminViewer) return state.agents
      return state.agents.filter((a) => (a.groupId || a.skill) === state.currentGroupId)
    },
    peerAgents(state) {
      return state.agents.filter(
        (a) =>
          a.id !== state.currentCsId &&
          a.online &&
          (state.isAdminViewer || (a.groupId || a.skill) === state.currentGroupId),
      )
    },
  },
  actions: {
    setCurrentCs(id: string, groupId?: string, isAdmin = false) {
      this.currentCsId = id
      this.isAdminViewer = isAdmin
      localStorage.setItem('csdesk_cs_id', id)
      if (groupId) {
        this.currentGroupId = groupId
        localStorage.setItem('csdesk_group_id', groupId)
      }
    },
    scopeAgents(agents: CSAgent[]) {
      if (this.isAdminViewer) return agents
      return agents.filter((a) => (a.groupId || a.skill) === this.currentGroupId)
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
      this.agents = this.scopeAgents(agents)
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
    async sendChat(content: string) {
      if (!this.activeId) {
        this.lastError = '未选择会话'
        return
      }
      const text = content.trim()
      if (!text) return
      this.lastError = ''
      // Optimistic local bubble so the composer feels responsive.
      const optimistic: ChatMessage = {
        id: crypto.randomUUID(),
        sessionId: this.activeId,
        from: this.currentCsId,
        fromRole: 'cs',
        fromName: '我',
        content: text,
        ts: Date.now(),
        source: 'human',
      }
      this.pushMessage(optimistic)
      // Prefer HTTP so reply works even when WS is down (published single-port).
      try {
        const msg = await api.sendMessage(this.activeId, text)
        this.pushMessage(msg)
      } catch (e) {
        // Fallback to WS frame if available.
        if (this.sock && this.connected) {
          this.sock.send({ type: 'chat', sessionId: this.activeId, content: text })
          return
        }
        this.lastError = e instanceof Error ? e.message : '发送失败'
        throw e
      }
    },
    sendTyping() {
      if (!this.activeId || !this.sock || !this.connected) return
      this.sock.send({ type: 'typing', sessionId: this.activeId })
    },
    async assign(sessionId: string, csId?: string) {
      const id = csId || this.currentCsId
      if (!id) {
        this.lastError = '未识别当前坐席'
        throw new Error(this.lastError)
      }
      this.lastError = ''
      try {
        const sess = await api.assign(sessionId, id)
        this.lastError = ''
        this.upsertSession(sess)
        this.sock?.send({ type: 'assign', sessionId, meta: { csId: id } })
        return sess
      } catch (e) {
        this.lastError = e instanceof Error ? e.message : '接入失败'
        throw e
      }
    },
    async transfer(sessionId: string, csId: string) {
      this.lastError = ''
      try {
        const sess = await api.assign(sessionId, csId)
        this.upsertSession(sess)
        this.sock?.send({ type: 'assign', sessionId, meta: { csId } })
        await this.refreshAll()
        if (this.activeId === sessionId) await this.openSession(sessionId)
      } catch (e) {
        this.lastError = e instanceof Error ? e.message : '转接失败'
        throw e
      }
    },
    async updateActiveMeta(body: { summary?: string; skill?: string; tags?: string[] }) {
      if (!this.activeId) return
      const sess = await api.updateSession(this.activeId, body)
      this.upsertSession(sess)
    },
    async updateActiveLead(body: {
      leadName?: string
      phone?: string
      address?: string
      userLat?: number
      userLng?: number
    }) {
      if (!this.activeId) return
      const sess = await api.updateLeadAsStaff(this.activeId, {
        ...body,
        source: 'staff',
      })
      this.upsertSession(sess)
      return sess
    },
    async closeActive() {
      if (!this.activeId) return
      await api.close(this.activeId)
      await this.refreshAll()
      await this.openSession(this.activeId)
    },
    async takeNext() {
      const next = this.queue[0]
      if (!next) return
      await this.assign(next.id)
      await this.openSession(next.id)
    },
    onEnvelope(env: Envelope) {
      if (env.type === 'error' && env.content) {
        this.lastError = env.content
      }
      if (env.type === 'session' && env.meta) {
        if (Array.isArray(env.meta.sessions)) this.sessions = env.meta.sessions as Session[]
        if (Array.isArray(env.meta.queue)) this.queue = env.meta.queue as Session[]
        if (Array.isArray(env.meta.agents)) this.agents = this.scopeAgents(env.meta.agents as CSAgent[])
      }
      if (env.type === 'presence' && env.meta) {
        if (Array.isArray(env.meta.agents)) this.agents = this.scopeAgents(env.meta.agents as CSAgent[])
        if (Array.isArray(env.meta.queue)) this.queue = env.meta.queue as Session[]
      }
      if (env.type === 'escalate' && env.meta?.session) {
        const sess = env.meta.session as Session
        const offeredGroup = String(env.meta.groupId || sess.groupId || '')
        if (
          !this.isAdminViewer &&
          offeredGroup &&
          offeredGroup !== this.currentGroupId
        ) {
          return
        }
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
      // Deduplicate optimistic local bubble vs server echo by content+role near same time.
      const dup = list.findIndex(
        (m) =>
          m.id === msg.id ||
          (m.fromRole === msg.fromRole &&
            m.content === msg.content &&
            Math.abs(m.ts - msg.ts) < 5000),
      )
      if (dup >= 0) list[dup] = { ...list[dup], ...msg, id: msg.id || list[dup].id }
      else list.push(msg)
      this.messages[msg.sessionId] = list
      this.lastPreview[msg.sessionId] = msg.content
      if (msg.sessionId !== this.activeId && msg.fromRole === 'user') {
        this.unread[msg.sessionId] = (this.unread[msg.sessionId] || 0) + 1
      }
      const sess = this.sessions.find((s) => s.id === msg.sessionId)
      if (sess) {
        this.upsertSession({ ...sess, updatedAt: msg.ts, messageCount: list.length })
      }
    },
  },
})
