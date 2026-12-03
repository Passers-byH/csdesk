import { config } from './config'
import type { CSAgent, KnowledgeDoc, RagHit, Session, ChatMessage } from './types'

async function req<T>(path: string, init?: RequestInit): Promise<T> {
  const res = await fetch(`${config.apiBase()}${path}`, {
    headers: { 'Content-Type': 'application/json', ...(init?.headers || {}) },
    ...init,
  })
  if (!res.ok) {
    const text = await res.text()
    throw new Error(text || res.statusText)
  }
  return res.json() as Promise<T>
}

export const api = {
  health: () => req<{ ok: boolean; engine: string }>('/api/health'),
  stats: () => req<Record<string, number>>('/api/stats'),
  sessions: () => req<Session[]>('/api/sessions'),
  session: (id: string) => req<{ session: Session; messages: ChatMessage[] }>(`/api/sessions/${id}`),
  assign: (sessionId: string, csId: string) =>
    req<Session>(`/api/sessions/${sessionId}/assign`, {
      method: 'POST',
      body: JSON.stringify({ csId }),
    }),
  updateSession: (
    sessionId: string,
    body: { summary?: string; skill?: string; tags?: string[] },
  ) =>
    req<Session>(`/api/sessions/${sessionId}`, {
      method: 'PATCH',
      body: JSON.stringify(body),
    }),
  close: (sessionId: string) =>
    req<Session>(`/api/sessions/${sessionId}/close`, { method: 'POST' }),
  cs: () => req<CSAgent[]>('/api/cs'),
  queue: () => req<Session[]>('/api/queue'),
  kbList: () => req<KnowledgeDoc[]>('/api/kb'),
  kbCreate: (doc: Partial<KnowledgeDoc>) =>
    req<KnowledgeDoc>('/api/kb', { method: 'POST', body: JSON.stringify(doc) }),
  kbUpdate: (id: string, doc: Partial<KnowledgeDoc>) =>
    req<KnowledgeDoc>(`/api/kb/${id}`, { method: 'PUT', body: JSON.stringify(doc) }),
  kbDelete: (id: string) => req<{ ok: boolean }>(`/api/kb/${id}`, { method: 'DELETE' }),
  kbSearch: (q: string) => req<RagHit[]>(`/api/kb/search?q=${encodeURIComponent(q)}`),
}
