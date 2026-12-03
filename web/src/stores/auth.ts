import { defineStore } from 'pinia'
import { api } from '../lib/api'
import type { AppUser } from '../lib/types'

const TOKEN_KEY = 'csdesk_token'
const USER_KEY = 'csdesk_auth_user'

export const useAuthStore = defineStore('auth', {
  state: () => ({
    token: localStorage.getItem(TOKEN_KEY) || '',
    user: (() => {
      try {
        return JSON.parse(localStorage.getItem(USER_KEY) || 'null') as AppUser | null
      } catch {
        return null
      }
    })(),
    booted: false,
  }),
  getters: {
    isLoggedIn: (s) => Boolean(s.token && s.user),
    isAdmin: (s) => s.user?.role === 'admin',
    isCS: (s) => s.user?.role === 'cs' || s.user?.role === 'admin',
  },
  actions: {
    persist() {
      if (this.token) localStorage.setItem(TOKEN_KEY, this.token)
      else localStorage.removeItem(TOKEN_KEY)
      if (this.user) localStorage.setItem(USER_KEY, JSON.stringify(this.user))
      else localStorage.removeItem(USER_KEY)
    },
    async boot() {
      if (!this.token) {
        this.booted = true
        return
      }
      try {
        this.user = await api.me()
        this.persist()
      } catch {
        this.logout()
      } finally {
        this.booted = true
      }
    },
    async refreshMe() {
      if (!this.token) return null
      this.user = await api.me()
      this.persist()
      return this.user
    },
    async login(username: string, password: string) {
      const res = await api.login(username, password)
      this.token = res.token
      this.user = res.user
      this.persist()
      return res.user
    },
    async register(payload: {
      username: string
      password: string
      displayName?: string
      phone?: string
    }) {
      const res = await api.register(payload)
      this.token = res.token
      this.user = res.user
      this.persist()
      return res.user
    },
    logout() {
      this.token = ''
      this.user = null
      this.persist()
    },
  },
})
