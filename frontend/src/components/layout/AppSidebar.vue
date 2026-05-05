<!-- frontend/src/components/layout/AppSidebar.vue -->
<template>
  <aside class="sidebar">
    <div class="sidebar__logo">SMS Gateway</div>
    <nav class="sidebar__nav">
      <RouterLink class="sidebar__link" :to="{ name: 'devices' }">
        <span class="sidebar__icon">📱</span> Мои устройства
      </RouterLink>
      <RouterLink class="sidebar__link" :to="{ name: 'sms' }">
        <span class="sidebar__icon">💬</span> SMS Сообщения
      </RouterLink>
      <RouterLink class="sidebar__link" :to="{ name: 'api-keys' }">
        <span class="sidebar__icon">🔑</span> API Интеграция
      </RouterLink>
    </nav>
    <button class="sidebar__logout" @click="handleLogout">Выйти</button>
  </aside>
</template>

<script setup>
import { useRouter } from 'vue-router'
import { useAuthStore } from '../../stores/auth'

const router = useRouter()
const auth = useAuthStore()

async function handleLogout() {
  await auth.signOut()
  router.push({ name: 'auth' })
}
</script>

<style scoped>
.sidebar {
  width: 220px;
  min-height: 100vh;
  background: #1a1a2e;
  display: flex;
  flex-direction: column;
  padding: 24px 0;
  flex-shrink: 0;
}
.sidebar__logo {
  font-size: 18px;
  font-weight: 700;
  color: #fff;
  padding: 0 20px 24px;
  border-bottom: 1px solid rgba(255,255,255,0.08);
}
.sidebar__nav {
  display: flex;
  flex-direction: column;
  gap: 4px;
  padding: 16px 12px;
  flex: 1;
}
.sidebar__link {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 10px 12px;
  border-radius: 8px;
  color: rgba(255,255,255,0.65);
  text-decoration: none;
  font-size: 14px;
  transition: background 0.15s, color 0.15s;
}
.sidebar__link:hover,
.sidebar__link.router-link-active {
  background: rgba(255,255,255,0.08);
  color: #fff;
}
.sidebar__logout {
  margin: 12px;
  padding: 10px;
  background: transparent;
  border: 1px solid rgba(255,255,255,0.15);
  border-radius: 8px;
  color: rgba(255,255,255,0.5);
  cursor: pointer;
  font-size: 13px;
  transition: border-color 0.15s, color 0.15s;
}
.sidebar__logout:hover {
  border-color: rgba(255,255,255,0.4);
  color: #fff;
}
</style>
