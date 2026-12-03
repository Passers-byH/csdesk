<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { api } from '../../lib/api'
import type { AccountRole, AppRole, CSGroup } from '../../lib/types'

const roles = ref<AppRole[]>([])
const groups = ref<CSGroup[]>([])
const loading = ref(false)
const error = ref('')
const notice = ref('')

const form = ref({
  id: '',
  code: '',
  name: '',
  baseRole: 'cs' as AccountRole,
  groupId: 'general',
  newGroupId: '',
  newGroupName: '',
  newGroupLat: '',
  newGroupLng: '',
  enabled: true,
})

const cascadeTimeoutSec = ref(30)
const groupGeo = ref<Record<string, { lat: string; lng: string }>>({})

const baseRoleLabel: Record<AccountRole, string> = {
  user: '普通用户',
  cs: '客服',
  admin: '管理员',
}

const groupOptions = computed(() => {
  const map = new Map<string, string>()
  for (const g of groups.value) map.set(g.id, g.name)
  for (const r of roles.value) {
    if (r.groupId && !map.has(r.groupId)) map.set(r.groupId, r.groupId)
  }
  return [...map.entries()].map(([id, name]) => ({ id, name }))
})

const filtered = computed(() => [...roles.value].sort((a, b) => a.baseRole.localeCompare(b.baseRole) || a.name.localeCompare(b.name)))

async function load() {
  loading.value = true
  error.value = ''
  try {
    const [r, g, settings] = await Promise.all([
      api.roles(),
      api.csGroups(),
      api.cascadeSettings().catch(() => ({ cascadeTimeoutSec: 30 })),
    ])
    roles.value = r
    groups.value = g
    cascadeTimeoutSec.value = settings.cascadeTimeoutSec || 30
    const next: Record<string, { lat: string; lng: string }> = {}
    for (const item of g) {
      next[item.id] = {
        lat: item.lat != null ? String(item.lat) : '',
        lng: item.lng != null ? String(item.lng) : '',
      }
    }
    groupGeo.value = next
  } catch (e) {
    error.value = e instanceof Error ? e.message : '加载失败'
  } finally {
    loading.value = false
  }
}

function reset() {
  form.value = {
    id: '',
    code: '',
    name: '',
    baseRole: 'cs',
    groupId: 'general',
    newGroupId: '',
    newGroupName: '',
    newGroupLat: '',
    newGroupLng: '',
    enabled: true,
  }
}

function edit(role: AppRole) {
  form.value = {
    id: role.id,
    code: role.code,
    name: role.name,
    baseRole: role.baseRole,
    groupId: role.groupId || 'general',
    newGroupId: '',
    newGroupName: '',
    newGroupLat: '',
    newGroupLng: '',
    enabled: role.enabled,
  }
}

async function ensureGroup() {
  const id = form.value.newGroupId.trim().toLowerCase().replace(/[^a-z0-9_-]/g, '')
  const name = form.value.newGroupName.trim() || form.value.name.trim()
  if (!id) return form.value.groupId
  await api.createCSGroup({
    id,
    name: name || id,
    lat: Number(form.value.newGroupLat) || 0,
    lng: Number(form.value.newGroupLng) || 0,
  })
  form.value.groupId = id
  form.value.newGroupId = ''
  form.value.newGroupName = ''
  form.value.newGroupLat = ''
  form.value.newGroupLng = ''
  groups.value = await api.csGroups()
  return id
}

async function saveGroupGeo(g: CSGroup) {
  const geo = groupGeo.value[g.id] || { lat: '', lng: '' }
  await api.updateCSGroup(g.id, {
    name: g.name,
    lat: Number(geo.lat) || 0,
    lng: Number(geo.lng) || 0,
  })
  notice.value = `已更新分组坐标：${g.name}`
  await load()
}

async function saveCascade() {
  const res = await api.saveCascadeSettings(Number(cascadeTimeoutSec.value) || 30)
  cascadeTimeoutSec.value = res.cascadeTimeoutSec
  notice.value = `级联等待已设为 ${res.cascadeTimeoutSec} 秒`
}

async function save() {
  error.value = ''
  notice.value = ''
  try {
    if (form.value.newGroupId.trim()) {
      await ensureGroup()
    }
    const payload = {
      code: form.value.code.trim(),
      name: form.value.name.trim(),
      baseRole: form.value.baseRole,
      groupId: form.value.groupId,
      enabled: form.value.enabled,
    }
    if (!payload.code || !payload.name) {
      error.value = '请填写角色编码与名称'
      return
    }
    if (form.value.id) {
      await api.updateRole(form.value.id, payload)
      notice.value = '角色已更新'
    } else {
      await api.createRole(payload)
      notice.value = '角色已创建'
    }
    reset()
    await load()
  } catch (e) {
    error.value = e instanceof Error ? e.message : '保存失败'
  }
}

async function toggleEnabled(role: AppRole) {
  await api.updateRole(role.id, { enabled: !role.enabled })
  await load()
}

async function remove(role: AppRole) {
  if (!confirm(`确认删除角色「${role.name}」？`)) return
  try {
    await api.deleteRole(role.id)
    if (form.value.id === role.id) reset()
    notice.value = '角色已删除'
    await load()
  } catch (e) {
    error.value = e instanceof Error ? e.message : '删除失败'
  }
}

function formatTime(ts: number) {
  if (!ts) return '系统内置'
  return new Date(ts).toLocaleString('zh-CN', {
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
  })
}

onMounted(load)
</script>

<template>
  <div class="roles">
    <header class="head">
      <div>
        <h2>角色分组</h2>
        <p>按角色绑定客服分组；分组坐标用于广告留资就近推送，超时级联下一近邻组。</p>
      </div>
      <button class="btn btn-ghost" type="button" @click="load">刷新</button>
    </header>

    <p v-if="error" class="error">{{ error }}</p>
    <p v-if="notice" class="notice">{{ notice }}</p>

    <div class="grid">
      <section class="panel">
        <h3>{{ form.id ? '编辑角色' : '新增角色' }}</h3>
        <form class="form" @submit.prevent="save">
          <label>
            角色编码
            <input
              v-model="form.code"
              class="field"
              :disabled="Boolean(form.id)"
              required
              placeholder="例如 cs_vip"
            />
          </label>
          <label>
            显示名称
            <input v-model="form.name" class="field" required placeholder="例如 VIP 客服" />
          </label>
          <label>
            基础权限
            <select v-model="form.baseRole" class="field">
              <option value="cs">客服</option>
              <option value="admin">管理员</option>
              <option value="user">普通用户</option>
            </select>
          </label>
          <label v-if="form.baseRole === 'cs' || form.baseRole === 'admin'">
            归属分组
            <select v-model="form.groupId" class="field">
              <option v-for="g in groupOptions" :key="g.id" :value="g.id">{{ g.name }}（{{ g.id }}）</option>
            </select>
          </label>
          <div v-if="form.baseRole === 'cs' || form.baseRole === 'admin'" class="new-group">
            <p class="hint">或新建分组并绑定到该角色</p>
            <label>
              新分组 ID
              <input v-model="form.newGroupId" class="field" placeholder="vip" />
            </label>
            <label>
              新分组名称
              <input v-model="form.newGroupName" class="field" placeholder="VIP 组" />
            </label>
            <label>
              纬度
              <input v-model="form.newGroupLat" class="field" placeholder="31.2304" />
            </label>
            <label>
              经度
              <input v-model="form.newGroupLng" class="field" placeholder="121.4737" />
            </label>
          </div>
          <label class="check">
            <input v-model="form.enabled" type="checkbox" />
            启用角色
          </label>
          <div class="actions">
            <button class="btn btn-primary" type="submit">保存</button>
            <button class="btn btn-ghost" type="button" @click="reset">清空</button>
          </div>
        </form>
      </section>

      <section class="panel list">
        <h3>角色列表 {{ filtered.length }}{{ loading ? ' · 加载中' : '' }}</h3>
        <article v-for="role in filtered" :key="role.id" class="row-card">
          <div class="top">
            <div>
              <strong>{{ role.name }}</strong>
              <span class="code">{{ role.code }}</span>
            </div>
            <span class="chip" :class="{ ok: role.enabled, warn: !role.enabled }">
              {{ role.enabled ? '启用' : '停用' }}
            </span>
          </div>
          <p>
            {{ baseRoleLabel[role.baseRole] || role.baseRole }}
            <template v-if="role.baseRole === 'cs' || role.baseRole === 'admin'">
              · 分组 {{ groupOptions.find((g) => g.id === role.groupId)?.name || role.groupId }}
            </template>
            · {{ formatTime(role.createdAt) }}
          </p>
          <div class="actions">
            <button class="btn btn-ghost" type="button" @click="edit(role)">编辑</button>
            <button class="btn btn-ghost" type="button" @click="toggleEnabled(role)">
              {{ role.enabled ? '停用' : '启用' }}
            </button>
            <button class="btn btn-ghost" type="button" @click="remove(role)">删除</button>
          </div>
        </article>
        <p v-if="!filtered.length && !loading" class="empty">暂无角色</p>
      </section>
    </div>

    <section class="panel geo">
      <h3>分组坐标与级联等待</h3>
      <p class="hint">留资用户按距离推送到最近组；该组超时未接待则推送下一近邻组。</p>
      <form class="cascade" @submit.prevent="saveCascade">
        <label>
          级联等待（秒）
          <input v-model.number="cascadeTimeoutSec" class="field" type="number" min="5" max="600" />
        </label>
        <button class="btn btn-primary" type="submit">保存等待时间</button>
      </form>
      <article v-for="g in groups" :key="g.id" class="row-card">
        <div class="top">
          <strong>{{ g.name }}</strong>
          <span class="code">{{ g.id }}</span>
        </div>
        <div v-if="groupGeo[g.id]" class="geo-fields">
          <label>
            纬度
            <input v-model="groupGeo[g.id].lat" class="field" placeholder="纬度" />
          </label>
          <label>
            经度
            <input v-model="groupGeo[g.id].lng" class="field" placeholder="经度" />
          </label>
          <button class="btn btn-ghost" type="button" @click="saveGroupGeo(g)">保存坐标</button>
        </div>
      </article>
    </section>
  </div>
</template>

<style scoped>
.head {
  display: flex;
  justify-content: space-between;
  gap: 1rem;
  align-items: end;
  margin-bottom: 0.85rem;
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

.error {
  color: var(--danger);
}

.notice {
  color: var(--ok);
}

.grid {
  display: grid;
  grid-template-columns: minmax(280px, 360px) 1fr;
  gap: 1rem;
}

@media (max-width: 960px) {
  .grid {
    grid-template-columns: 1fr;
  }
}

.panel {
  background: rgba(255, 255, 255, 0.72);
  border: 1px solid rgba(11, 61, 74, 0.08);
  border-radius: 16px;
  padding: 1rem 1.1rem;
}

.panel h3 {
  margin: 0 0 0.85rem;
  font-size: 1rem;
}

.form {
  display: grid;
  gap: 0.7rem;
}

.form label {
  display: grid;
  gap: 0.3rem;
  font-size: 0.86rem;
  color: var(--muted);
}

.field {
  width: 100%;
  border: 1px solid rgba(11, 61, 74, 0.14);
  border-radius: 10px;
  padding: 0.55rem 0.7rem;
  background: #fff;
  color: var(--ink);
}

.check {
  display: flex !important;
  align-items: center;
  gap: 0.45rem;
  grid-template-columns: none !important;
}

.new-group {
  display: grid;
  gap: 0.55rem;
  padding: 0.65rem 0.7rem;
  border-radius: 12px;
  background: rgba(11, 61, 74, 0.04);
}

.hint {
  margin: 0;
  font-size: 0.8rem;
  color: var(--muted);
}

.actions {
  display: flex;
  flex-wrap: wrap;
  gap: 0.45rem;
}

.list {
  display: grid;
  gap: 0.7rem;
  align-content: start;
}

.row-card {
  padding: 0.8rem 0.85rem;
  border-radius: 12px;
  background: rgba(255, 255, 255, 0.9);
  border: 1px solid rgba(11, 61, 74, 0.06);
}

.top {
  display: flex;
  justify-content: space-between;
  gap: 0.5rem;
  align-items: center;
}

.code {
  margin-left: 0.45rem;
  color: var(--muted);
  font-size: 0.85rem;
}

.row-card p {
  margin: 0.35rem 0 0.55rem;
  color: var(--muted);
  font-size: 0.86rem;
}

.chip {
  font-size: 0.75rem;
  padding: 0.15rem 0.5rem;
  border-radius: 999px;
  background: rgba(11, 61, 74, 0.08);
}

.chip.ok {
  color: var(--ok);
  background: rgba(46, 125, 50, 0.12);
}

.chip.warn {
  color: var(--danger);
  background: rgba(180, 35, 24, 0.1);
}

.empty {
  margin: 0;
  color: var(--muted);
}

.geo {
  margin-top: 1rem;
}

.geo .hint {
  margin: 0 0 0.75rem;
  color: var(--muted);
  font-size: 0.86rem;
}

.cascade {
  display: flex;
  flex-wrap: wrap;
  gap: 0.65rem;
  align-items: end;
  margin-bottom: 0.85rem;
}

.cascade label {
  display: grid;
  gap: 0.3rem;
  font-size: 0.86rem;
  color: var(--muted);
}

.geo-fields {
  display: grid;
  grid-template-columns: 1fr 1fr auto;
  gap: 0.55rem;
  align-items: end;
  margin-top: 0.55rem;
}

.geo-fields label {
  display: grid;
  gap: 0.3rem;
  font-size: 0.8rem;
  color: var(--muted);
}

@media (max-width: 720px) {
  .geo-fields {
    grid-template-columns: 1fr;
  }
}
</style>
