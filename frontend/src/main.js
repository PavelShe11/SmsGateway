import { createApp } from 'vue'
import { createPinia } from 'pinia'
import router from './router'
import App from './App.vue'
import './style.css'
import { installHotkeys } from './composables/hotkeys'
import { onUnauthorized } from './api/client'
import { useAuthStore } from './stores/auth'

installHotkeys()

const app = createApp(App)
app.use(createPinia())
app.use(router)
// 401 на любом запросе вне входа: сессия кончилась — забыть вход и показать экран входа.
// Сторы сбросит router.beforeEach при следующем входе.
onUnauthorized(() => {
  useAuthStore().expire()
  router.push({ name: 'auth' })
})
app.mount('#app')

// Только в сборке: в dev service worker перехватывал бы навигацию Vite.
if (import.meta.env.PROD && 'serviceWorker' in navigator) {
  navigator.serviceWorker.register('/sw.js').catch(() => {})
}
