<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { api } from '../../lib/api'
import type { CSGroup } from '../../lib/types'

const groups = ref<CSGroup[]>([])
const loading = ref(false)
const error = ref('')
const notice = ref('')
const cascadeTimeoutSec = ref(30)

const form = ref({
  id: '',
  name: '',
  lat: '',
  lng: '',
  editing: false,
})

const groupGeo = ref<Record<string, { lat: string; lng: string; name: string }>>({})

async function load() {
  loading.value = true
  error.value = ''
  try {
    const [g, settings] = await Promise.all([
      api.csGroups(),
      api.cascadeSettings().catch(() => ({ cascadeTimeoutSec: 30 })),
    ])
    groups.value = g
    cascadeTimeoutSec.value = settings.cascadeTimeoutSec || 30
    const next: Record<string, { lat: string; lng: string; name: string }> = {}
    for (const item of g) {
      next[item.id] = {
        name: item.name,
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
  form.value = { id: '', name: '', lat: '', lng: '', editing: false }
}

function edit(g: CSGroup) {
  form.value = {
    id: g.id,
    name: g.name,
    lat: g.lat != null ? String(g.lat) : '',
    lng: g.lng != null ? String(g.lng) : '',
    editing: true,
  }
}

async function save() {
  error.value = ''
  notice.value = ''
  try {
    const id = form.value.id.trim().toLowerCase().replace(/[^a-z0-9_-]/g, '')
    const name = form.value.name.trim()
    if (!id || !name) {
      error.value = '请填写分组 ID 与名称'
      return
    }
    const lat = Number(form.value.lat) || 0
    const lng = Number(form.value.lng) || 0
    if (form.value.editing) {
      await api.updateCSGroup(id, { name, lat, lng })
      notice.value = '分组已更新'
    } else {
      await api.createCSGroup({ id, name, lat, lng })
      notice.value = '分组已创建'
    }
    reset()
    await load()
  } catch (e) {
    error.value = e instanceof Error ? e.message : '保存失败'
  }
}

async function saveRow(id: string) {
  const row = groupGeo.value[id]
  if (!row) return
  error.value = ''
  notice.value = ''
  try {
    await api.updateCSGroup(id, {
      name: row.name.trim() || id,
      lat: Number(row.lat) || 0,
      lng: Number(row.lng) || 0,
    })
    notice.value = `已保存分组「${row.name || id}」`
    await load()
  } catch (e) {
    error.value = e instanceof Error ? e.message : '保存失败'
  }
}

async function saveCascade() {
  const res = await api.saveCascadeSettings(Number(cascadeTimeoutSec.value) || 30)
  cascadeTimeoutSec.value = res.cascadeTimeoutSec
  notice.value = `级联等待已设为 ${res.cascadeTimeoutSec} 秒`
}

onMounted(load)
</script>

<template>
  <div class="groups">
    <header class="head">
      <div>
        <h2>客服分组</h2>
        <p>
          独立管理客服分组与坐标；留资就近推送与级联超时在此配置。用户归属分组在「用户管理」中单独指定。
        </p>
      </div>
      <button class="btn btn-ghost" type="button" @click="load">刷新</button>
    </header>

    <p v-if="error" class="error">{{ error }}</p>
    <p v-if="notice" class="notice">{{ notice }}</p>

    <div class="grid">
      <section class="panel">
        <h3>{{ form.editing ? '编辑分组' : '新增分组' }}</h3>
        <form class="form" @submit.prevent="save">
          <label>
            分组 ID
            <input
              v-model="form.id"
              class="field"
              :disabled="form.editing"
              required
              placeholder="例如 vip"
            />
          </label>
          <label>
            分组名称
            <input v-model="form.name" class="field" required placeholder="例如 VIP 组" />
          </label>
          <div class="money-row">
            <label>
              纬度
              <input v-model="form.lat" class="field" placeholder="31.2304" />
            </label>
            <label>
              经度
              <input v-model="form.lng" class="field" placeholder="121.4737" />
            </label>
          </div>
          <div class="actions">
            <button class="btn btn-primary" type="submit">保存</button>
            <button class="btn btn-ghost" type="button" @click="reset">清空</button>
          </div>
        </form>

        <form class="cascade" @submit.prevent="saveCascade">
          <h4>级联等待</h4>
          <p class="hint">最近组超时未接待时，推送下一近邻组。</p>
          <label>
            等待秒数
            <input v-model.number="cascadeTimeoutSec" class="field" type="number" min="5" max="600" />
          </label>
          <button class="btn btn-primary" type="submit">保存等待时间</button>
        </form>
      </section>

      <section class="panel list">
        <h3>分组列表 {{ groups.length }}{{ loading ? ' · 加载中' : '' }}</h3>
        <article v-for="g in groups" :key="g.id" class="row-card">
          <div class="top">
            <div>
              <strong>{{ groupGeo[g.id]?.name || g.name }}</strong>
              <span class="code">{{ g.id }}</span>
            </div>
            <button class="btn btn-ghost" type="button" @click="edit(g)">编辑</button>
          </div>
          <div v-if="groupGeo[g.id]" class="geo-fields">
            <label>
              名称
              <input v-model="groupGeo[g.id].name" class="field" />
            </label>
            <label>
              纬度
              <input v-model="groupGeo[g.id].lat" class="field" />
            </label>
            <label>
              经度
              <input v-model="groupGeo[g.id].lng" class="field" />
            </label>
            <button class="btn btn-ghost" type="button" @click="saveRow(g.id)">保存</button>
          </div>
        </article>
        <p v-if="!groups.length && !loading" class="empty">暂无分组</p>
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

.panel h3,
.cascade h4 {
  margin: 0 0 0.75rem;
  font-size: 0.95rem;
  color: var(--ink);
}

.form,
.cascade {
  display: grid;
  gap: 0.7rem;
}

.cascade {
  margin-top: 1.2rem;
  padding-top: 1rem;
  border-top: 1px solid var(--line);
}

.form label,
.cascade label,
.geo-fields label {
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

.money-row {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 0.65rem;
}

.actions {
  display: flex;
  gap: 0.4rem;
}

.hint {
  margin: 0;
  color: var(--muted);
  font-size: 0.85rem;
}

.list {
  max-height: 75vh;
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
  align-items: center;
}

.row-card strong {
  color: var(--ink);
  margin-right: 0.35rem;
}

.code {
  color: var(--muted);
  font-size: 0.82rem;
}

.geo-fields {
  display: grid;
  grid-template-columns: 1.2fr 1fr 1fr auto;
  gap: 0.45rem;
  align-items: end;
  margin-top: 0.55rem;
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
  .grid,
  .money-row,
  .geo-fields {
    grid-template-columns: 1fr;
  }
}
</style>
