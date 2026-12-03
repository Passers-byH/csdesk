<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { api } from '../../lib/api'
import type { AccountRole, AppRole, AppUser, CSGroup } from '../../lib/types'

const users = ref<AppUser[]>([])
const roles = ref<AppRole[]>([])
const groups = ref<CSGroup[]>([])
const loading = ref(false)
const error = ref('')
const notice = ref('')
const query = ref('')
const roleFilter = ref<'all' | AccountRole>('all')

const form = ref({
  id: '',
  username: '',
  password: '',
  displayName: '',
  role: 'user' as AccountRole,
  roleId: '',
  skill: 'general',
  groupId: 'general',
  phone: '',
  enabled: true,
})

const roleLabel: Record<AccountRole, string> = {
  user: '用户',
  cs: '客服',
  admin: '管理员',
}

const roleName = (id?: string, fallback?: AccountRole) => {
  if (id) {
    const hit = roles.value.find((r) => r.id === id)
    if (hit) return hit.name
  }
  return fallback ? roleLabel[fallback] : '—'
}

const groupName = (id?: string) => {
  if (!id) return ''
  return groups.value.find((g) => g.id === id)?.name || id
}

const csRoles = computed(() => roles.value.filter((r) => r.enabled && (r.baseRole === 'cs' || r.baseRole === 'admin')))

const filtered = computed(() => {
  let list = users.value
  if (roleFilter.value !== 'all') list = list.filter((u) => u.role === roleFilter.value)
  const q = query.value.trim().toLowerCase()
  if (q) {
    list = list.filter(
      (u) =>
        u.username.toLowerCase().includes(q) ||
        u.displayName.toLowerCase().includes(q) ||
        u.phone.toLowerCase().includes(q),
    )
  }
  return list
})

async function load() {
  loading.value = true
  error.value = ''
  try {
    const [u, r, g] = await Promise.all([api.users(), api.roles(), api.csGroups()])
    users.value = u
    roles.value = r
    groups.value = g
  } catch (e) {
    error.value = e instanceof Error ? e.message : '加载失败'
  } finally {
    loading.value = false
  }
}

function applyRoleId(roleId: string) {
  form.value.roleId = roleId
  const hit = roles.value.find((r) => r.id === roleId)
  if (!hit) return
  form.value.role = hit.baseRole
  if (hit.baseRole === 'cs' || hit.baseRole === 'admin') {
    form.value.groupId = hit.groupId || 'general'
    form.value.skill = form.value.groupId
  }
}

function reset() {
  form.value = {
    id: '',
    username: '',
    password: '',
    displayName: '',
    role: 'user',
    roleId: '',
    skill: 'general',
    groupId: 'general',
    phone: '',
    enabled: true,
  }
}

function edit(u: AppUser) {
  form.value = {
    id: u.id,
    username: u.username,
    password: '',
    displayName: u.displayName,
    role: u.role,
    roleId: u.roleId || '',
    skill: u.skill || u.groupId || 'general',
    groupId: u.groupId || u.skill || 'general',
    phone: u.phone || '',
    enabled: u.enabled,
  }
}

async function save() {
  error.value = ''
  notice.value = ''
  try {
    if (form.value.roleId) applyRoleId(form.value.roleId)
    const payload = {
      displayName: form.value.displayName,
      role: form.value.role,
      roleId: form.value.roleId,
      skill: form.value.groupId || form.value.skill,
      groupId: form.value.groupId || form.value.skill,
      phone: form.value.phone,
      enabled: form.value.enabled,
    }
    if (form.value.id) {
      await api.updateUser(form.value.id, {
        ...payload,
        ...(form.value.password ? { password: form.value.password } : {}),
      })
      notice.value = '用户已更新'
    } else {
      if (!form.value.username || form.value.password.length < 6) {
        error.value = '新建用户需要用户名和至少 6 位密码'
        return
      }
      await api.createUser({
        username: form.value.username,
        password: form.value.password,
        ...payload,
      })
      notice.value = '用户已创建'
    }
    reset()
    await load()
  } catch (e) {
    error.value = e instanceof Error ? e.message : '保存失败'
  }
}

async function toggleEnabled(u: AppUser) {
  await api.updateUser(u.id, { enabled: !u.enabled })
  await load()
}

async function remove(u: AppUser) {
  if (!confirm(`确认删除用户 ${u.username}？`)) return
  await api.deleteUser(u.id)
  if (form.value.id === u.id) reset()
  await load()
}

function formatTime(ts: number) {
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
  <div class="users">
    <header class="head">
      <div>
        <h2>用户管理</h2>
        <p>管理系统管理员、客服坐席与普通用户账号。可绑定自定义角色。</p>
      </div>
      <button class="btn btn-ghost" type="button" @click="load">刷新</button>
    </header>

    <div class="toolbar">
      <div class="filters">
        <button
          v-for="f in [
            ['all', '全部'],
            ['admin', '管理员'],
            ['cs', '客服'],
            ['user', '用户'],
          ] as const"
          :key="f[0]"
          class="btn btn-ghost"
          :class="{ on: roleFilter === f[0] }"
          type="button"
          @click="roleFilter = f[0]"
        >
          {{ f[1] }}
        </button>
      </div>
      <input v-model="query" class="field" placeholder="搜索用户名 / 昵称 / 手机号" />
    </div>

    <p v-if="error" class="error">{{ error }}</p>
    <p v-if="notice" class="notice">{{ notice }}</p>

    <div class="grid">
      <section class="panel">
        <h3>{{ form.id ? '编辑用户' : '新建用户' }}</h3>
        <form class="form" @submit.prevent="save">
          <label>
            用户名
            <input
              v-model="form.username"
              class="field"
              :disabled="Boolean(form.id)"
              :required="!form.id"
              placeholder="登录名"
            />
          </label>
          <label>
            {{ form.id ? '重置密码（留空不改）' : '密码' }}
            <input
              v-model="form.password"
              class="field"
              type="password"
              :required="!form.id"
              minlength="6"
              placeholder="至少 6 位"
            />
          </label>
          <label>
            显示名
            <input v-model="form.displayName" class="field" />
          </label>
          <label>
            自定义角色
            <select
              class="field"
              :value="form.roleId"
              @change="applyRoleId(($event.target as HTMLSelectElement).value)"
            >
              <option value="">不指定（使用基础角色）</option>
              <option v-for="r in roles" :key="r.id" :value="r.id">
                {{ r.name }} · {{ roleLabel[r.baseRole] }}
              </option>
            </select>
          </label>
          <label>
            基础角色
            <select v-model="form.role" class="field" :disabled="Boolean(form.roleId)">
              <option value="user">用户</option>
              <option value="cs">客服</option>
              <option value="admin">管理员</option>
            </select>
          </label>
          <label v-if="form.role === 'cs' || form.role === 'admin'">
            客服分组
            <select
              v-model="form.groupId"
              class="field"
              :disabled="Boolean(form.roleId)"
              @change="form.skill = form.groupId"
            >
              <option v-for="g in groups" :key="g.id" :value="g.id">{{ g.name }}</option>
              <option
                v-for="r in csRoles.filter((x) => !groups.some((g) => g.id === x.groupId))"
                :key="'role-' + r.id"
                :value="r.groupId"
              >
                {{ r.name }}（{{ r.groupId }}）
              </option>
            </select>
          </label>
          <label>
            手机号
            <input v-model="form.phone" class="field" />
          </label>
          <label class="check">
            <input v-model="form.enabled" type="checkbox" />
            启用账号
          </label>
          <div class="actions">
            <button class="btn btn-primary" type="submit">保存</button>
            <button class="btn btn-ghost" type="button" @click="reset">清空</button>
          </div>
        </form>
      </section>

      <section class="panel list">
        <h3>账号列表 {{ filtered.length }}{{ loading ? ' · 加载中' : '' }}</h3>
        <article v-for="u in filtered" :key="u.id" class="row-card">
          <div class="top">
            <div>
              <strong>{{ u.displayName }}</strong>
              <span class="uname">@{{ u.username }}</span>
            </div>
            <span class="chip" :class="{ ok: u.enabled, warn: !u.enabled }">
              {{ u.enabled ? '启用' : '停用' }}
            </span>
          </div>
          <p>
            {{ roleName(u.roleId, u.role) }}
            <template v-if="u.role === 'cs' || u.role === 'admin'">
              · {{ groupName(u.groupId || u.skill) }}
            </template>
            <template v-if="u.phone"> · {{ u.phone }}</template>
            · {{ formatTime(u.createdAt) }}
          </p>
          <div class="actions">
            <button class="btn btn-ghost" type="button" @click="edit(u)">编辑</button>
            <button class="btn btn-ghost" type="button" @click="toggleEnabled(u)">
              {{ u.enabled ? '停用' : '启用' }}
            </button>
            <button class="btn btn-ghost" type="button" @click="remove(u)">删除</button>
          </div>
        </article>
        <p v-if="!filtered.length && !loading" class="empty">暂无用户</p>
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

.toolbar {
  display: flex;
  flex-wrap: wrap;
  gap: 0.65rem;
  justify-content: space-between;
  margin-bottom: 0.85rem;
}

.filters {
  display: flex;
  flex-wrap: wrap;
  gap: 0.35rem;
}

.filters .on {
  background: rgba(11, 61, 74, 0.1);
}

.toolbar .field {
  min-width: min(320px, 100%);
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

.uname {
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
</style>
