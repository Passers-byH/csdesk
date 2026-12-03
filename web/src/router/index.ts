import { createRouter, createWebHistory } from 'vue-router'
import { useAuthStore } from '../stores/auth'

const router = createRouter({
  history: createWebHistory(),
  routes: [
    {
      path: '/',
      name: 'h5',
      component: () => import('../views/H5Chat.vue'),
      meta: { title: '在线咨询' },
    },
    {
      path: '/login',
      name: 'login',
      component: () => import('../views/LoginView.vue'),
      meta: { title: '登录', guest: true },
    },
    {
      path: '/admin',
      component: () => import('../views/admin/AdminLayout.vue'),
      meta: { requiresAuth: true, roles: ['cs', 'admin'] },
      children: [
        { path: '', redirect: { name: 'desk' } },
        {
          path: 'desk',
          name: 'desk',
          component: () => import('../views/admin/DeskView.vue'),
          meta: { title: '接待台', requiresAuth: true, roles: ['cs', 'admin'] },
        },
        {
          path: 'kb',
          name: 'kb',
          component: () => import('../views/admin/KnowledgeView.vue'),
          meta: { title: '资料库', requiresAuth: true, roles: ['cs', 'admin'] },
        },
        {
          path: 'overview',
          name: 'overview',
          component: () => import('../views/admin/OverviewView.vue'),
          meta: { title: '总览', requiresAuth: true, roles: ['cs', 'admin'] },
        },
        {
          path: 'leads',
          name: 'leads',
          component: () => import('../views/admin/LeadsView.vue'),
          meta: { title: '留资用户', requiresAuth: true, roles: ['cs', 'admin'] },
        },
        {
          path: 'roles',
          name: 'roles',
          component: () => import('../views/admin/RolesView.vue'),
          meta: { title: '角色管理', requiresAuth: true, roles: ['admin'] },
        },
        {
          path: 'groups',
          name: 'groups',
          component: () => import('../views/admin/GroupsView.vue'),
          meta: { title: '客服分组', requiresAuth: true, roles: ['admin'] },
        },
        {
          path: 'users',
          name: 'users',
          component: () => import('../views/admin/UsersView.vue'),
          meta: { title: '用户管理', requiresAuth: true, roles: ['admin'] },
        },
        {
          path: 'settings',
          name: 'settings',
          component: () => import('../views/admin/SettingsView.vue'),
          meta: { title: '大模型配置', requiresAuth: true, roles: ['admin'] },
        },
      ],
    },
    {
      path: '/:pathMatch(.*)*',
      redirect: '/',
    },
  ],
  scrollBehavior() {
    return { top: 0 }
  },
})

router.beforeEach(async (to) => {
  const auth = useAuthStore()
  if (!auth.booted) await auth.boot()

  const roles = (to.meta.roles as string[] | undefined) || []
  const requiresAuth = Boolean(to.meta.requiresAuth) || roles.length > 0

  if (requiresAuth && !auth.isLoggedIn) {
    return { name: 'login', query: { redirect: to.fullPath } }
  }
  if (requiresAuth && roles.length && auth.user && !roles.includes(auth.user.role)) {
    // H5 is guest-only; non-staff accounts cannot enter admin.
    return { name: 'login', query: { redirect: to.fullPath } }
  }
  if (to.meta.guest && auth.isLoggedIn && auth.isCS) {
    return { name: 'desk' }
  }
  return true
})

router.afterEach((to) => {
  const title = typeof to.meta.title === 'string' ? to.meta.title : ''
  document.title = title ? `${title} · 澄听客服` : '澄听客服 · CSDesk'
})

export default router
