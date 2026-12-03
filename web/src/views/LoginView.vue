<script setup lang="ts">
import { ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useAuthStore } from '../stores/auth'

const auth = useAuthStore()
const router = useRouter()
const route = useRoute()
const username = ref('')
const password = ref('')
const loading = ref(false)
const error = ref('')

async function submit() {
  error.value = ''
  loading.value = true
  try {
    const user = await auth.login(username.value.trim(), password.value)
    const redirect = typeof route.query.redirect === 'string' ? route.query.redirect : ''
    if (redirect) {
      await router.replace(redirect)
      return
    }
    if (user.role === 'admin' || user.role === 'cs') await router.replace('/admin/desk')
    else await router.replace('/')
  } catch (e) {
    error.value = e instanceof Error ? e.message : '登录失败'
  } finally {
    loading.value = false
  }
}
</script>

<template>
  <div class="auth-page">
    <form class="panel" @submit.prevent="submit">
      <div class="brand">
        <div class="mark" />
        <div>
          <h1>澄听</h1>
          <p>登录客服工作台或用户账号</p>
        </div>
      </div>

      <label>
        用户名
        <input v-model="username" class="field" required autocomplete="username" placeholder="admin / demo / cs_billing" />
      </label>
      <label>
        密码
        <input v-model="password" class="field" type="password" required autocomplete="current-password" placeholder="至少 6 位" />
      </label>

      <p v-if="error" class="error">{{ error }}</p>
      <button class="btn btn-accent" type="submit" :disabled="loading">
        {{ loading ? '登录中…' : '登录' }}
      </button>

      <p class="foot">
        还没有账号？
        <RouterLink to="/register">注册</RouterLink>
        ·
        <RouterLink to="/">回 H5</RouterLink>
      </p>
      <p class="hint">默认管理员 admin / Admin123 · 演示用户 demo / Demo123</p>
    </form>
  </div>
</template>

<style scoped>
.auth-page {
  min-height: 100dvh;
  display: grid;
  place-items: center;
  padding: 1.25rem;
}

.panel {
  width: min(420px, 100%);
  display: grid;
  gap: 0.85rem;
  padding: 1.35rem;
  border-radius: var(--radius);
  background: rgba(255, 250, 243, 0.82);
  border: 1px solid var(--line);
  box-shadow: var(--shadow);
  animation: rise-in 0.35s ease both;
}

.brand {
  display: flex;
  gap: 0.8rem;
  align-items: center;
  margin-bottom: 0.35rem;
}

.mark {
  width: 44px;
  height: 44px;
  border-radius: 14px;
  background: linear-gradient(145deg, var(--ink), var(--ink-soft));
}

.brand h1 {
  margin: 0;
  font-family: var(--font-serif);
  color: var(--ink);
}

.brand p,
.hint,
.foot {
  margin: 0;
  color: var(--muted);
  font-size: 0.88rem;
}

label {
  display: grid;
  gap: 0.35rem;
  font-size: 0.9rem;
}

.error {
  margin: 0;
  color: var(--danger);
}

.foot a {
  color: var(--amber-deep);
}
</style>
