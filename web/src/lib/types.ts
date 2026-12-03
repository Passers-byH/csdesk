export type Role = 'user' | 'agent' | 'cs' | 'system' | 'admin'
export type Stage = 'agent' | 'queued' | 'human' | 'closed'
export type AccountRole = 'user' | 'cs' | 'admin'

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
  groupId?: string
  csId?: string
  csName?: string
  summary: string
  tags: string[]
  createdAt: number
  updatedAt: number
  closedAt?: number
  messageCount: number
  leadName?: string
  phone?: string
  address?: string
  clientIp?: string
  userLat?: number
  userLng?: number
  routeGroupIds?: string[]
  routeIndex?: number
  routeOfferedAt?: number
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
  groupId?: string
  online: boolean
  load: number
  maxLoad: number
  lastSeen: number
}

export interface CSGroup {
  id: string
  name: string
  sortOrder: number
  lat?: number
  lng?: number
}

export type KnowledgeVisibility = 'public' | 'private'

export interface KnowledgeDoc {
  id: string
  title: string
  category: string
  content: string
  tags: string[]
  updatedAt: number
  enabled: boolean
  visibility: KnowledgeVisibility
  groupId?: string
}

export interface RagHit {
  doc: KnowledgeDoc
  score: number
  snippet: string
  source?: string
}

export interface LLMSettings {
  id: string
  provider: string
  apiBase: string
  apiKeyMasked: string
  hasApiKey: boolean
  embedApiBase: string
  embedApiKeyMasked: string
  hasEmbedApiKey: boolean
  chatModel: string
  embedModel: string
  embedDim: number
  temperature: number
  systemPrompt: string
  enabled: boolean
  updatedAt: number
}

export interface LLMProviderPreset {
  id: string
  label: string
  apiBase: string
  chatModel: string
  embedModel: string
  embedDim: number
  embedApiBase: string
  hint: string
}

export interface LLMSettingsResponse {
  settings: LLMSettings
  presets: LLMProviderPreset[]
}

export interface EmbedStatus {
  total: number
  embedded: number
  pending: number
  llmReady: boolean
  ready?: boolean
  mode?: string
  model?: string
  upstream?: string
  via?: string
  baseUrl?: string
}

export interface ReindexResult {
  ok: number
  failed: number
  errors?: string[]
  status: EmbedStatus
}

export type LeadConvertResult = 'pending' | 'following' | 'signed' | 'lost' | 'ended'
export type LeadSource = 'chat' | 'ads' | 'staff'

export interface LeadUser {
  id: string
  sessionId?: string
  userId?: string
  groupId: string
  name: string
  phone: string
  address: string
  clientIp?: string
  userLat?: number
  userLng?: number
  source?: LeadSource | string
  stage?: Stage | string
  csId?: string
  csName?: string
  convertResult?: LeadConvertResult | string
  convertNote?: string
  signedAt?: number
  endedAt?: number
  periodAmount?: number
  deposit?: number
  convertBy?: string
  convertAt?: number
  createdAt: number
  updatedAt: number
}

export const LEAD_SOURCE_OPTIONS: { value: LeadSource | 'all'; label: string }[] = [
  { value: 'all', label: '全部来源' },
  { value: 'ads', label: '广告页留资' },
  { value: 'chat', label: '聊天留资' },
  { value: 'staff', label: '坐席录入' },
]

export const LEAD_CONVERT_OPTIONS: { value: LeadConvertResult; label: string }[] = [
  { value: 'pending', label: '未转化' },
  { value: 'following', label: '跟进中' },
  { value: 'signed', label: '已签约' },
  { value: 'lost', label: '未成交' },
  { value: 'ended', label: '已结束' },
]

export interface LeadPage {
  items: LeadUser[]
  total: number
  page: number
  pageSize: number
  withPhone: number
  complete: number
}

export const LEAD_PAGE_SIZES = [10, 20, 50] as const
export type LeadPageSize = (typeof LEAD_PAGE_SIZES)[number]

export interface AppUser {
  id: string
  username: string
  displayName: string
  role: AccountRole
  roleId?: string
  skill: string
  groupId?: string
  phone: string
  enabled: boolean
  createdAt: number
  updatedAt: number
}

export interface AppRole {
  id: string
  code: string
  name: string
  baseRole: AccountRole
  enabled: boolean
  createdAt: number
}

export interface AuthResponse {
  token: string
  user: AppUser
}
