import { config } from './config'
import type {
  AppUser,
  AuthResponse,
  AppRole,
  CSAgent,
  CSGroup,
  EmbedStatus,
  ChatMessage,
  KnowledgeDoc,
  KnowledgeVisibility,
  LeadUser,
  LeadPage,
  LeadPageSize,
  LeadConvertResult,
  LeadSource,
  LLMSettings,
  LLMSettingsResponse,
  RagHit,
  ReindexResult,
  Session,
} from './types'

function authHeader(): HeadersInit {
  const token = localStorage.getItem('csdesk_token') || ''
  return token ? { Authorization: `Bearer ${token}` } : {}
}

async function req<T>(path: string, init?: RequestInit): Promise<T> {
  const res = await fetch(`${config.apiBase()}${path}`, {
    headers: {
      'Content-Type': 'application/json',
      ...authHeader(),
      ...(init?.headers || {}),
    },
    ...init,
  })
  if (!res.ok) {
    let message = res.statusText
    try {
      const data = await res.json()
      if (data?.error) message = data.error
    } catch {
      const text = await res.text().catch(() => '')
      if (text) message = text
    }
    throw new Error(message || res.statusText)
  }
  return res.json() as Promise<T>
}

export const api = {
  health: () => req<{ ok: boolean; engine: string }>('/api/health'),
  stats: () => req<Record<string, number>>('/api/stats'),
  login: (username: string, password: string) =>
    req<AuthResponse>('/api/auth/login', {
      method: 'POST',
      body: JSON.stringify({ username, password }),
    }),
  register: (payload: {
    username: string
    password: string
    displayName?: string
    phone?: string
  }) =>
    req<AuthResponse>('/api/auth/register', {
      method: 'POST',
      body: JSON.stringify(payload),
    }),
  me: () => req<AppUser>('/api/auth/me'),
  users: () => req<AppUser[]>('/api/users'),
  createUser: (payload: Partial<AppUser> & { password: string; username: string }) =>
    req<AppUser>('/api/users', { method: 'POST', body: JSON.stringify(payload) }),
  updateUser: (id: string, payload: Partial<AppUser> & { password?: string }) =>
    req<AppUser>(`/api/users/${id}`, { method: 'PUT', body: JSON.stringify(payload) }),
  deleteUser: (id: string) => req<{ ok: boolean }>(`/api/users/${id}`, { method: 'DELETE' }),
  sessions: () => req<Session[]>('/api/sessions'),
  leads: (params?: {
    page?: number
    pageSize?: LeadPageSize | number
    stage?: string
    convertResult?: string
    source?: LeadSource | string
    q?: string
    groupId?: string
    onlyComplete?: boolean
    createdFrom?: string
    createdTo?: string
    signedFrom?: string
    signedTo?: string
    endedFrom?: string
    endedTo?: string
  }) => {
    const qs = new URLSearchParams()
    if (params?.page) qs.set('page', String(params.page))
    if (params?.pageSize) qs.set('pageSize', String(params.pageSize))
    if (params?.stage && params.stage !== 'all') qs.set('stage', params.stage)
    if (params?.convertResult && params.convertResult !== 'all') {
      qs.set('convertResult', params.convertResult)
    }
    if (params?.source && params.source !== 'all') qs.set('source', params.source)
    if (params?.q?.trim()) qs.set('q', params.q.trim())
    if (params?.groupId && params.groupId !== 'all') qs.set('groupId', params.groupId)
    if (params?.onlyComplete) qs.set('onlyComplete', '1')
    if (params?.createdFrom) qs.set('createdFrom', params.createdFrom)
    if (params?.createdTo) qs.set('createdTo', params.createdTo)
    if (params?.signedFrom) qs.set('signedFrom', params.signedFrom)
    if (params?.signedTo) qs.set('signedTo', params.signedTo)
    if (params?.endedFrom) qs.set('endedFrom', params.endedFrom)
    if (params?.endedTo) qs.set('endedTo', params.endedTo)
    const suffix = qs.toString() ? `?${qs}` : ''
    return req<LeadPage>(`/api/leads${suffix}`)
  },
  updateLeadUser: (
    id: string,
    payload: {
      name?: string
      phone?: string
      address?: string
      groupId?: string
      convertResult?: LeadConvertResult | string
      convertNote?: string
      signedAt?: number
      endedAt?: number
      periodAmount?: number
      deposit?: number
      confirm?: boolean
    },
  ) =>
    req<LeadUser>(`/api/leads/${id}`, {
      method: 'PUT',
      body: JSON.stringify(payload),
    }),
  updateLeadAsStaff: (
    sessionId: string,
    payload: {
      leadName?: string
      phone?: string
      address?: string
      userLat?: number
      userLng?: number
      source?: LeadSource | string
    },
  ) =>
    req<Session>(`/api/sessions/${sessionId}/lead`, {
      method: 'POST',
      body: JSON.stringify(payload),
    }),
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
  sendMessage: (sessionId: string, content: string) =>
    req<ChatMessage>(`/api/sessions/${sessionId}/messages`, {
      method: 'POST',
      body: JSON.stringify({ content }),
    }),
  cs: () => req<CSAgent[]>('/api/cs'),
  csGroups: () => req<CSGroup[]>('/api/cs/groups'),
  createCSGroup: (payload: { id: string; name: string; lat?: number; lng?: number }) =>
    req<CSGroup>('/api/cs/groups', { method: 'POST', body: JSON.stringify(payload) }),
  updateCSGroup: (id: string, payload: { name?: string; lat?: number; lng?: number }) =>
    req<CSGroup>(`/api/cs/groups/${id}`, { method: 'PUT', body: JSON.stringify(payload) }),
  cascadeSettings: () => req<{ cascadeTimeoutSec: number }>('/api/settings/cascade'),
  saveCascadeSettings: (cascadeTimeoutSec: number) =>
    req<{ cascadeTimeoutSec: number }>('/api/settings/cascade', {
      method: 'PUT',
      body: JSON.stringify({ cascadeTimeoutSec }),
    }),
  submitLead: (
    sessionId: string,
    payload: {
      leadName?: string
      phone?: string
      address?: string
      userLat?: number
      userLng?: number
      userId?: string
      source?: LeadSource | string
    },
  ) =>
    req<Session>(`/api/sessions/${sessionId}/lead`, {
      method: 'POST',
      body: JSON.stringify(payload),
    }),
  roles: () => req<AppRole[]>('/api/roles'),
  createRole: (payload: Partial<AppRole> & { code: string; name: string }) =>
    req<AppRole>('/api/roles', { method: 'POST', body: JSON.stringify(payload) }),
  updateRole: (id: string, payload: Partial<AppRole>) =>
    req<AppRole>(`/api/roles/${id}`, { method: 'PUT', body: JSON.stringify(payload) }),
  deleteRole: (id: string) => req<{ ok: boolean }>(`/api/roles/${id}`, { method: 'DELETE' }),
  queue: () => req<Session[]>('/api/queue'),
  kbList: () => req<KnowledgeDoc[]>('/api/kb'),
  kbCreate: (doc: Partial<KnowledgeDoc>) =>
    req<KnowledgeDoc>('/api/kb', { method: 'POST', body: JSON.stringify(doc) }),
  kbUpdate: (id: string, doc: Partial<KnowledgeDoc>) =>
    req<KnowledgeDoc>(`/api/kb/${id}`, { method: 'PUT', body: JSON.stringify(doc) }),
  kbDelete: (id: string) => req<{ ok: boolean }>(`/api/kb/${id}`, { method: 'DELETE' }),
  kbSearch: (q: string) => req<RagHit[]>(`/api/kb/search?q=${encodeURIComponent(q)}`),
  kbImport: async (file: File, meta: {
    title?: string
    category?: string
    tags?: string
    visibility?: KnowledgeVisibility
    groupId?: string
  }) => {
    const body = new FormData()
    body.append('file', file)
    if (meta.title) body.append('title', meta.title)
    if (meta.category) body.append('category', meta.category)
    if (meta.tags) body.append('tags', meta.tags)
    if (meta.visibility) body.append('visibility', meta.visibility)
    if (meta.groupId) body.append('groupId', meta.groupId)
    const res = await fetch(`${config.apiBase()}/api/kb/import`, {
      method: 'POST',
      headers: { ...authHeader() },
      body,
    })
    if (!res.ok) {
      let message = res.statusText
      try {
        const data = await res.json()
        if (data?.error) message = data.error
      } catch {
        /* ignore */
      }
      throw new Error(message || res.statusText)
    }
    return res.json() as Promise<KnowledgeDoc>
  },
  kbEmbedStatus: () => req<EmbedStatus>('/api/kb/embed-status'),
  kbReindex: () => req<ReindexResult>('/api/kb/reindex', { method: 'POST' }),
  llmSettings: () => req<LLMSettingsResponse>('/api/llm/settings'),
  saveLLMSettings: (
    payload: Partial<LLMSettings> & {
      apiKey?: string
      clearApiKey?: boolean
      embedApiKey?: string
      clearEmbedApiKey?: boolean
    },
  ) =>
    req<LLMSettingsResponse>('/api/llm/settings', {
      method: 'PUT',
      body: JSON.stringify(payload),
    }),
  testLLM: () =>
    req<{ ok: boolean; reply: string; provider?: string; chatModel?: string; embedReady?: boolean }>(
      '/api/llm/test',
      { method: 'POST' },
    ),
}
