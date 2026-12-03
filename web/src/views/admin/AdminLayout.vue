<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { config } from '../../lib/config'
import { ImSocket } from '../../lib/ws'
import { useAuthStore } from '../../stores/auth'
import { useDeskStore } from '../../stores/desk'

const route = useRoute()
const router = useRouter()
const auth = useAuthStore()
const desk = useDeskStore()

const online = ref(false)
const navError = ref('')
let sock: ImSocket | null = null
let pollTimer = 0

const isDesk = computed(() => route.name === 'desk' || route.path.startsWith('/admin/desk'))
const displayName = computed(() => auth.user?.displayName || auth.user?.username || '未登录')
const roleText = computed(() => {
  switch (auth.user?.role) {
    case 'admin':
      return '管理员'
    case 'cs':
      return `客服 · ${auth.user.skill || 'general'}`
    default:
      return auth.user?.role || ''
  }
})

const nav = computed(() => {
  const items = [
    {
      to: '/admin/overview',
      name: 'overview',
      label: '总览',
      desc: '运营数据',
      badge: null as number | null,
      roles: ['cs', 'admin'],
    },
    {
      to: '/admin/desk',
      name: 'desk',
      label: '接待台',
      desc: '会话接待',
      badge: desk.queuedCount + desk.unreadTotal || null,
      roles: ['cs', 'admin'],
    },
    {
      to: '/admin/kb',
      name: 'kb',
      label: '资料库',
      desc: '文档 / RAG',
      badge: null as number | null,
      roles: ['cs', 'admin'],
    },
    {
      to: '/admin/leads',
      name: 'leads',
      label: '留资用户',
      desc: '线索管理',
      badge: null as number | null,
      roles: ['cs', 'admin'],
    },
    {
      to: '/admin/roles',
      name: 'roles',
      label: '角色管理',
      desc: '权限角色',
      badge: null as number | null,
      roles: ['admin'],
    },
    {
      to: '/admin/groups',
      name: 'groups',
      label: '客服分组',
      desc: '分组与坐标',
      badge: null as number | null,
      roles: ['admin'],
    },
    {
      to: '/admin/users',
      name: 'users',
      label: '用户管理',
      desc: '账号权限',
      badge: null as number | null,
      roles: ['admin'],
    },
    {
      to: '/admin/settings',
      name: 'settings',
      label: '大模型',
      desc: '密钥与向量',
      badge: null as number | null,
      roles: ['admin'],
    },
  ]
  const role = auth.user?.role || ''
  return items.filter((item) => item.roles.includes(role))
})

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
    window.location.assign(to)
  }
}

function logout() {
  sock?.close()
  auth.logout()
  router.push('/login')
}

function connect() {
  sock?.close()
  if (!auth.user || (auth.user.role !== 'cs' && auth.user.role !== 'admin')) return

  // Admin can sit as general CS using their own id; dedicated CS use account id.
  const csId = auth.user.id
  const csName = auth.user.displayName || auth.user.username
  const groupId = auth.user.groupId || auth.user.skill || 'general'
  const skill = auth.user.skill || groupId
  const isAdmin = auth.user.role === 'admin'
  desk.setCurrentCs(csId, groupId, isAdmin)

  // Refresh /me so server ensures cs_agents roster before assign/send.
  void auth.refreshMe()

  const url =
    `${config.wsUrl()}?role=cs` +
    `&csId=${encodeURIComponent(csId)}` +
    `&userId=${encodeURIComponent(csId)}` +
    `&userName=${encodeURIComponent(csName)}` +
    `&groupId=${encodeURIComponent(groupId)}` +
    `&skill=${encodeURIComponent(skill)}` +
    `&isAdmin=${isAdmin ? '1' : '0'}`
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

watch(
  () => auth.user?.id,
  () => connect(),
)

onMounted(() => {
  connect()
  void desk.refreshAll()
  pollTimer = window.setInterval(() => {
    void desk.refreshAll()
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
        <div class="who">
          <strong>{{ displayName }}</strong>
          <span>{{ roleText }}</span>
        </div>
        <p class="status">
          <span class="dot" :class="{ on: online }" />
          {{ online ? '已上线 · 即时通道已连接' : '连接中…' }}
        </p>
        <button class="linkish" type="button" @click="go('/')">打开用户 H5</button>
        <button class="linkish danger" type="button" @click="logout">退出登录</button>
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
  gap: 0.55rem;
  padding: 0.35rem;
}

.who {
  display: grid;
  gap: 0.15rem;
}

.who strong {
  color: var(--ink);
}

.who span,
.status {
  color: var(--muted);
  font-size: 0.82rem;
}

.status {
  display: flex;
  align-items: center;
  gap: 0.45rem;
  margin: 0;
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

.linkish.danger {
  color: var(--danger);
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
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
  .nav-text small {
    display: none;
  }
}
</style>
