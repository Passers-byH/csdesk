<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { api } from '../../lib/api'
import type { AccountRole, AppRole } from '../../lib/types'

const roles = ref<AppRole[]>([])
const loading = ref(false)
const error = ref('')
const notice = ref('')

const form = ref({
  id: '',
  code: '',
  name: '',
  baseRole: 'cs' as AccountRole,
  enabled: true,
})

const baseRoleLabel: Record<AccountRole, string> = {
  user: '普通用户',
  cs: '客服',
  admin: '管理员',
}

const filtered = computed(() =>
  [...roles.value].sort((a, b) => a.baseRole.localeCompare(b.baseRole) || a.name.localeCompare(b.name)),
)

async function load() {
  loading.value = true
  error.value = ''
  try {
    roles.value = await api.roles()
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
    enabled: true,
  }
}

function edit(role: AppRole) {
  form.value = {
    id: role.id,
    code: role.code,
    name: role.name,
    baseRole: role.baseRole,
    enabled: role.enabled,
  }
}

async function save() {
  error.value = ''
  notice.value = ''
  try {
    const payload = {
      code: form.value.code.trim(),
      name: form.value.name.trim(),
      baseRole: form.value.baseRole,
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
        <h2>角色管理</h2>
        <p>角色只定义权限基类（管理员 / 客服 / 用户），与客服分组相互独立。</p>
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

.grid {
  display: grid;
  grid-template-columns: minmax(0, 0.9fr) minmax(0, 1.1fr);
  gap: 0.85rem;
}

.panel {
  border: 1px solid var(--line);
  background: color-mix(in srgb, var(--paper) 92%, transparent);
  padding: 0.85rem;
}

.panel h3 {
  margin: 0 0 0.75rem;
  font-size: 0.95rem;
  color: var(--ink);
}

.form {
  display: grid;
  gap: 0.7rem;
}

.form label {
  display: grid;
  gap: 0.3rem;
  color: var(--muted);
  font-size: 0.86rem;
}

.field {
  width: 100%;
  border: 1px solid var(--line);
  background: rgba(255, 250, 243, 0.9);
  border-radius: 14px;
  padding: 0.75rem 0.9rem;
  color: var(--ink);
}

.check {
  display: inline-flex;
  gap: 0.35rem;
  align-items: center;
  color: var(--muted);
}

.actions {
  display: flex;
  gap: 0.4rem;
  flex-wrap: wrap;
}

.list {
  max-height: 70vh;
  overflow: auto;
}

.row-card {
  padding: 0.7rem 0.75rem;
  border-bottom: 1px solid var(--line);
}

.row-card .top {
  display: flex;
  justify-content: space-between;
  gap: 0.5rem;
}

.row-card strong {
  color: var(--ink);
  margin-right: 0.35rem;
}

.code {
  color: var(--muted);
  font-size: 0.82rem;
}

.row-card p {
  margin: 0.35rem 0 0;
  color: var(--muted);
  font-size: 0.88rem;
}

.chip {
  display: inline-block;
  padding: 0.08rem 0.4rem;
  border: 1px solid var(--line);
  font-size: 0.75rem;
  color: var(--muted);
}

.chip.ok {
  color: #1f6b3a;
}

.chip.warn {
  color: #8a5a12;
}

.error {
  color: #a12622;
}

.notice {
  color: #1f6b3a;
}

.empty {
  color: var(--muted);
}

@media (max-width: 900px) {
  .grid {
    grid-template-columns: 1fr;
  }
}
</style>
