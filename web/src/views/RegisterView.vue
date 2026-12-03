<script setup lang="ts">
import { ref } from 'vue'
import { useRouter } from 'vue-router'
import { useAuthStore } from '../stores/auth'

const auth = useAuthStore()
const router = useRouter()
const username = ref('')
const displayName = ref('')
const phone = ref('')
const password = ref('')
const loading = ref(false)
const error = ref('')

async function submit() {
  error.value = ''
  loading.value = true
  try {
    await auth.register({
      username: username.value.trim(),
      password: password.value,
      displayName: displayName.value.trim(),
      phone: phone.value.trim(),
    })
    await router.replace('/')
  } catch (e) {
    error.value = e instanceof Error ? e.message : '注册失败'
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
          <h1>注册账号</h1>
          <p>注册后可作为 H5 咨询用户登录</p>
        </div>
      </div>

      <label>
        用户名
        <input v-model="username" class="field" required minlength="2" autocomplete="username" />
      </label>
      <label>
        昵称
        <input v-model="displayName" class="field" placeholder="可选，默认用用户名" />
      </label>
      <label>
        手机号
        <input v-model="phone" class="field" placeholder="可选" />
      </label>
      <label>
        密码
        <input v-model="password" class="field" type="password" required minlength="6" autocomplete="new-password" />
      </label>

      <p v-if="error" class="error">{{ error }}</p>
      <button class="btn btn-accent" type="submit" :disabled="loading">
        {{ loading ? '提交中…' : '注册并进入咨询' }}
      </button>
      <p class="foot">
        已有账号？
        <RouterLink to="/login">去登录</RouterLink>
      </p>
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
