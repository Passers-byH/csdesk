<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { config } from '../../lib/config'
import { ImSocket } from '../../lib/ws'
import { useDeskStore } from '../../stores/desk'

const route = useRoute()
const router = useRouter()
const desk = useDeskStore()

const csOptions = [
  { id: 'cs-billing-01', name: '小陈·账单', skill: 'billing' },
  { id: 'cs-product-01', name: '小周·产品', skill: 'product' },
  { id: 'cs-tech-01', name: '小李·技术', skill: 'technical' },
  { id: 'cs-general-01', name: '小王·综合', skill: 'general' },
]
const selected = ref(localStorage.getItem('csdesk_cs_id') || csOptions[0].id)
const online = ref(false)
const navError = ref('')
let sock: ImSocket | null = null
let pollTimer = 0

const current = computed(() => csOptions.find((c) => c.id === selected.value) || csOptions[0])
const isDesk = computed(() => route.name === 'desk' || route.path.startsWith('/admin/desk'))

const nav = computed(() => [
  {
    to: '/admin/overview',
    name: 'overview',
    label: '总览',
    desc: '运营数据',
    badge: null as number | null,
  },
  {
    to: '/admin/desk',
    name: 'desk',
    label: '接待台',
    desc: '会话接待',
    badge: desk.queuedCount + desk.unreadTotal || null,
  },
  {
    to: '/admin/kb',
    name: 'kb',
    label: '知识库',
    desc: 'RAG 条目',
    badge: null as number | null,
  },
])

function isActive(item: { to: string; name: string }) {
  return route.name === item.name || route.path === item.to || route.path.startsWith(item.to + '/')
}

async function go(to: string) {
  navError.value = ''
  try {
    if (route.path === to) return
    await router.push(to)
  } catch (e) {
    navError.value = e instanceof Error ? e.message : '菜单跳转失败'
    // hard fallback if SPA navigation is blocked
    window.location.assign(to)
  }
}

function connect() {
  sock?.close()
  const cs = current.value
  desk.setCurrentCs(cs.id)
  const url = `${config.wsUrl()}?role=cs&csId=${encodeURIComponent(cs.id)}&userId=${encodeURIComponent(cs.id)}&userName=${encodeURIComponent(cs.name)}`
  sock = new ImSocket(url)
  desk.bindSocket(sock)
  sock.connect()
  const timer = window.setInterval(() => {
    online.value = sock?.status === 'open'
    desk.connected = online.value
    if (online.value) {
      window.clearInterval(timer)
      sock?.send({ type: 'join' })
      desk.refreshAll()
    }
  }, 200)
}

watch(selected, () => connect())

onMounted(() => {
  connect()
  pollTimer = window.setInterval(() => {
    if (desk.connected) desk.refreshAll()
  }, 15000)
})

onUnmounted(() => {
  sock?.close()
  window.clearInterval(pollTimer)
})
</script>

<template>
  <div class="admin">
    <aside class="side">
      <div class="brand">
        <div class="mark" aria-hidden="true" />
        <div>
          <strong>澄听后台</strong>
          <span>客服工作台</span>
        </div>
      </div>

      <nav class="menu" aria-label="后台菜单">
        <button
          v-for="item in nav"
          :key="item.to"
          type="button"
          class="nav-item"
          :class="{ active: isActive(item) }"
          :aria-current="isActive(item) ? 'page' : undefined"
          @click="go(item.to)"
        >
          <span class="nav-text">
            <strong>{{ item.label }}</strong>
            <small>{{ item.desc }}</small>
          </span>
          <span v-if="item.badge" class="badge">{{ item.badge > 99 ? '99+' : item.badge }}</span>
        </button>
      </nav>

      <p v-if="navError" class="nav-error">{{ navError }}</p>

      <div class="identity">
        <label>
          接入身份
          <select v-model="selected" class="field">
            <option v-for="c in csOptions" :key="c.id" :value="c.id">
              {{ c.name }}
            </option>
          </select>
        </label>
        <p class="status">
          <span class="dot" :class="{ on: online }" />
          {{ online ? '已上线 · 即时通道已连接' : '连接中…' }}
        </p>
        <button class="linkish" type="button" @click="go('/')">打开用户 H5</button>
      </div>
    </aside>

    <main class="main" :class="{ scrollable: !isDesk }">
      <RouterView v-slot="{ Component }">
        <KeepAlive :include="['DeskView']">
          <component :is="Component" :key="route.fullPath" />
        </KeepAlive>
      </RouterView>
    </main>
  </div>
</template>

<style scoped>
.admin {
  height: 100dvh;
  display: grid;
  grid-template-columns: 248px minmax(0, 1fr);
  overflow: hidden;
}

.side {
  padding: 1.15rem 0.9rem;
  border-right: 1px solid var(--line);
  background: rgba(255, 250, 243, 0.72);
  backdrop-filter: blur(10px);
  display: flex;
  flex-direction: column;
  gap: 1.1rem;
  min-height: 0;
  z-index: 2;
}

.brand {
  display: flex;
  gap: 0.75rem;
  align-items: center;
  padding: 0.2rem 0.35rem;
}

.mark {
  width: 40px;
  height: 40px;
  border-radius: 12px;
  background: linear-gradient(145deg, var(--ink), var(--ink-soft));
  flex: 0 0 auto;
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

.menu {
  display: grid;
  gap: 0.4rem;
}

.nav-item {
  appearance: none;
  width: 100%;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 0.6rem;
  text-align: left;
  padding: 0.85rem 0.9rem;
  border-radius: 14px;
  border: 1px solid transparent;
  background: transparent;
  color: var(--muted);
  cursor: pointer;
  transition: background 0.15s ease, color 0.15s ease, border-color 0.15s ease;
}

.nav-item:hover {
  background: rgba(11, 61, 74, 0.07);
  color: var(--ink);
}

.nav-item.active {
  background: rgba(11, 61, 74, 0.12);
  border-color: rgba(11, 61, 74, 0.14);
  color: var(--ink);
  box-shadow: inset 3px 0 0 var(--amber);
}

.nav-text {
  display: grid;
  gap: 0.15rem;
  min-width: 0;
}

.nav-text strong {
  font-size: 0.98rem;
  font-weight: 650;
}

.nav-text small {
  color: var(--muted);
  font-size: 0.75rem;
}

.nav-item.active .nav-text small {
  color: var(--ink-soft);
}

.badge {
  min-width: 1.4rem;
  height: 1.4rem;
  padding: 0 0.35rem;
  border-radius: 999px;
  background: var(--amber);
  color: #2a1708;
  font-size: 0.72rem;
  font-weight: 700;
  display: inline-flex;
  align-items: center;
  justify-content: center;
}

.nav-error {
  margin: 0;
  color: var(--danger);
  font-size: 0.8rem;
  padding: 0 0.35rem;
}

.identity {
  margin-top: auto;
  display: grid;
  gap: 0.65rem;
  padding: 0.35rem;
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
  font-size: 0.82rem;
}

.dot {
  width: 8px;
  height: 8px;
  border-radius: 50%;
  background: #b7c4c8;
  flex: 0 0 auto;
}

.dot.on {
  background: var(--ok);
  animation: pulse-dot 1.6s ease-in-out infinite;
}

.linkish {
  appearance: none;
  border: none;
  background: transparent;
  padding: 0;
  text-align: left;
  font-size: 0.85rem;
  color: var(--amber-deep);
  cursor: pointer;
}

.linkish:hover {
  text-decoration: underline;
}

.main {
  min-width: 0;
  min-height: 0;
  overflow: hidden;
  padding: 1.15rem 1.25rem 1rem;
}

.main.scrollable {
  overflow: auto;
}

@media (max-width: 860px) {
  .admin {
    grid-template-columns: 1fr;
    grid-template-rows: auto 1fr;
    height: 100dvh;
  }
  .side {
    border-right: none;
    border-bottom: 1px solid var(--line);
  }
  .menu {
    grid-template-columns: repeat(3, minmax(0, 1fr));
  }
  .nav-item {
    padding: 0.7rem 0.55rem;
  }
  .nav-text small {
    display: none;
  }
  .identity {
    display: grid;
    grid-template-columns: 1fr auto;
    align-items: end;
  }
  .linkish {
    grid-column: 1 / -1;
  }
}
</style>
