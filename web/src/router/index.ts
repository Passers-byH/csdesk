import { createRouter, createWebHistory } from 'vue-router'

const router = createRouter({
  history: createWebHistory(),
  routes: [
    {
      path: '/',
      name: 'h5',
      component: () => import('../views/H5Chat.vue'),
    },
    {
      path: '/admin',
      component: () => import('../views/admin/AdminLayout.vue'),
      children: [
        { path: '', redirect: { name: 'desk' } },
        {
          path: 'desk',
          name: 'desk',
          component: () => import('../views/admin/DeskView.vue'),
          meta: { title: '接待台' },
        },
        {
          path: 'kb',
          name: 'kb',
          component: () => import('../views/admin/KnowledgeView.vue'),
          meta: { title: '知识库' },
        },
        {
          path: 'overview',
          name: 'overview',
          component: () => import('../views/admin/OverviewView.vue'),
          meta: { title: '总览' },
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

router.afterEach((to) => {
  const title = typeof to.meta.title === 'string' ? to.meta.title : ''
  document.title = title ? `${title} · 澄听客服` : '澄听客服 · CSDesk'
})

export default router
