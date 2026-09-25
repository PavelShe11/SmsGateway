import { createRouter, createWebHistory } from 'vue-router'
import AuthView from '../views/AuthView.vue'
import AppLayout from '../components/layout/AppLayout.vue'
import { useAuthStore } from '../stores/auth'
import { useDevicesStore } from '../stores/devices'
import { useSmsStore } from '../stores/sms'
import { useStatsStore } from '../stores/stats'
import { useApiKeysStore } from '../stores/apiKeys'
import { useWebhooksStore } from '../stores/webhooks'

const routes = [
  {
    path: '/auth',
    name: 'auth',
    component: AuthView,
    meta: { requiresGuest: true },
  },
  {
    path: '/',
    component: AppLayout,
    meta: { requiresAuth: true },
    children: [
      {
        path: '',
        redirect: { name: 'dashboard' },
      },
      {
        path: 'dashboard',
        name: 'dashboard',
        component: () => import('../views/DashboardView.vue'),
      },
      {
        path: 'devices',
        name: 'devices',
        component: () => import('../views/DevicesView.vue'),
      },
      {
        path: 'devices/:id',
        name: 'device-detail',
        component: () => import('../views/DeviceDetailView.vue'),
      },
      {
        path: 'sms',
        name: 'sms',
        component: () => import('../views/SmsView.vue'),
      },
      {
        path: 'api-keys',
        name: 'api-keys',
        component: () => import('../views/ApiKeysView.vue'),
      },
      {
        path: 'webhooks',
        name: 'webhooks',
        component: () => import('../views/WebhooksView.vue'),
      },
    ],
  },
  {
    path: '/:pathMatch(.*)*',
    redirect: '/',
  },
]

const router = createRouter({
  history: createWebHistory(),
  routes,
})

// Данные каждого домена (устройства, sms, статистика, api-ключи) живут в
// Pinia-сторах, которые сервер не привязывает к конкретному аккаунту — при
// логине под другим пользователем без reset() в них остаются данные
// предыдущего, а часть экранов (Dashboard, SmsView) не перезапрашивает их,
// если стор уже не пуст.
let wasAuthenticated = false

router.beforeEach(async (to) => {
  const auth = useAuthStore()

  await auth.initSession()

  if (auth.isAuthenticated && !wasAuthenticated) {
    useDevicesStore().reset()
    useSmsStore().reset()
    useStatsStore().reset()
    useApiKeysStore().reset()
    useWebhooksStore().reset()
  }
  wasAuthenticated = auth.isAuthenticated

  if (to.meta.requiresAuth && !auth.isAuthenticated) {
    return { name: 'auth' }
  }
  if (to.meta.requiresGuest && auth.isAuthenticated) {
    return { name: 'dashboard' }
  }
})

export default router
