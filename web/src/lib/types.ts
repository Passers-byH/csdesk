export type Role = 'user' | 'agent' | 'cs' | 'system'
export type Stage = 'agent' | 'queued' | 'human' | 'closed'

export interface Envelope {
  id: string
  type: string
  sessionId?: string
  from?: string
  fromRole?: Role
  fromName?: string
  to?: string
  content?: string
  meta?: Record<string, unknown>
  ts: number
}

export interface Session {
  id: string
  userId: string
  userName: string
  stage: Stage
  skill: string
  csId?: string
  csName?: string
  summary: string
  tags: string[]
  createdAt: number
  updatedAt: number
  closedAt?: number
  messageCount: number
}

export interface ChatMessage {
  id: string
  sessionId: string
  from: string
  fromRole: Role
  fromName: string
  content: string
  ts: number
  source?: string
}

export interface CSAgent {
  id: string
  name: string
  skill: string
  online: boolean
  load: number
  maxLoad: number
  lastSeen: number
}

export interface KnowledgeDoc {
  id: string
  title: string
  category: string
  content: string
  tags: string[]
  updatedAt: number
  enabled: boolean
}

export interface RagHit {
  doc: KnowledgeDoc
  score: number
  snippet: string
}
