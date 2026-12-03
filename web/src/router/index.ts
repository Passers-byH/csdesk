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
        { path: '', redirect: '/admin/desk' },
        {
          path: 'desk',
          name: 'desk',
          component: () => import('../views/admin/DeskView.vue'),
        },
        {
          path: 'kb',
          name: 'kb',
          component: () => import('../views/admin/KnowledgeView.vue'),
        },
        {
          path: 'overview',
          name: 'overview',
          component: () => import('../views/admin/OverviewView.vue'),
        },
      ],
    },
  ],
})

export default router
