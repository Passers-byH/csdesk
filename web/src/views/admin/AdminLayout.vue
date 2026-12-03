<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { RouterLink, RouterView, useRoute } from 'vue-router'
import { config } from '../../lib/config'
import { ImSocket } from '../../lib/ws'
import { useDeskStore } from '../../stores/desk'

const route = useRoute()
const desk = useDeskStore()
const csOptions = [
  { id: 'cs-billing-01', name: '小陈·账单', skill: 'billing' },
  { id: 'cs-product-01', name: '小周·产品', skill: 'product' },
  { id: 'cs-tech-01', name: '小李·技术', skill: 'technical' },
  { id: 'cs-general-01', name: '小王·综合', skill: 'general' },
]
const selected = ref(localStorage.getItem('csdesk_cs_id') || csOptions[0].id)
const online = ref(false)
let sock: ImSocket | null = null

const current = computed(() => csOptions.find((c) => c.id === selected.value) || csOptions[0])
const nav = [
  { to: '/admin/overview', label: '总览' },
  { to: '/admin/desk', label: '接待台' },
  { to: '/admin/kb', label: '知识库' },
]

function connect() {
  sock?.close()
  const cs = current.value
  desk.setCurrentCs(cs.id)
  const url = `${config.wsUrl()}?role=cs&csId=${encodeURIComponent(cs.id)}&userId=${encodeURIComponent(cs.id)}&userName=${encodeURIComponent(cs.name)}`
  sock = new ImSocket(url)
  desk.bindSocket(sock)
  sock.connect()
  const timer = setInterval(() => {
    online.value = sock?.status === 'open'
    desk.connected = online.value
    if (online.value) {
      clearInterval(timer)
      sock?.send({ type: 'join' })
      desk.refreshAll()
    }
  }, 200)
}

onMounted(() => connect())
onUnmounted(() => sock?.close())
</script>

<template>
  <div class="admin">
    <aside class="side">
      <div class="brand">
        <div class="mark" />
        <div>
          <strong>澄听后台</strong>
          <span>客服工作台</span>
        </div>
      </div>

      <nav>
        <RouterLink
          v-for="item in nav"
          :key="item.to"
          :to="item.to"
          class="nav-item"
          :class="{ active: route.path.startsWith(item.to) }"
        >
          {{ item.label }}
        </RouterLink>
      </nav>

      <div class="identity">
        <label>
          接入身份
          <select v-model="selected" class="field" @change="connect">
            <option v-for="c in csOptions" :key="c.id" :value="c.id">
              {{ c.name }}
            </option>
          </select>
        </label>
        <p class="status">
          <span class="dot" :class="{ on: online }" />
          {{ online ? '已上线' : '连接中…' }}
        </p>
        <RouterLink class="to-h5" to="/">打开用户 H5</RouterLink>
      </div>
    </aside>

    <main class="main">
      <RouterView />
    </main>
  </div>
</template>

<style scoped>
.admin {
  height: 100dvh;
  display: grid;
  grid-template-columns: 240px 1fr;
  overflow: hidden;
}

.side {
  padding: 1.25rem 1rem;
  border-right: 1px solid var(--line);
  background: rgba(255, 250, 243, 0.55);
  backdrop-filter: blur(10px);
  display: flex;
  flex-direction: column;
  gap: 1.5rem;
}

.brand {
  display: flex;
  gap: 0.75rem;
  align-items: center;
}

.mark {
  width: 40px;
  height: 40px;
  border-radius: 12px;
  background: linear-gradient(145deg, var(--ink), var(--ink-soft));
}

.brand strong {
  display: block;
  font-family: var(--font-serif);
  font-size: 1.15rem;
  color: var(--ink);
}

.brand span {
  color: var(--muted);
  font-size: 0.8rem;
}

nav {
  display: grid;
  gap: 0.35rem;
}

.nav-item {
  padding: 0.7rem 0.85rem;
  border-radius: 12px;
  color: var(--muted);
}

.nav-item.active,
.nav-item:hover {
  background: rgba(11, 61, 74, 0.08);
  color: var(--ink);
}

.identity {
  margin-top: auto;
  display: grid;
  gap: 0.65rem;
}

.identity label {
  display: grid;
  gap: 0.35rem;
  font-size: 0.85rem;
}

.status {
  display: flex;
  align-items: center;
  gap: 0.45rem;
  margin: 0;
  color: var(--muted);
  font-size: 0.85rem;
}

.dot {
  width: 8px;
  height: 8px;
  border-radius: 50%;
  background: #b7c4c8;
}

.dot.on {
  background: var(--ok);
  animation: pulse-dot 1.6s ease-in-out infinite;
}

.to-h5 {
  font-size: 0.85rem;
  color: var(--amber-deep);
}

.main {
  padding: 1.25rem 1.35rem 1rem;
  min-width: 0;
  min-height: 0;
  overflow: hidden;
}

@media (max-width: 860px) {
  .admin {
    grid-template-columns: 1fr;
  }
  .side {
    border-right: none;
    border-bottom: 1px solid var(--line);
  }
  nav {
    grid-template-columns: repeat(3, 1fr);
  }
}
</style>
