<template>
  <aside style="width:220px;flex-shrink:0;background:#0C0C0C;display:flex;flex-direction:column;height:100%;position:relative">

    <!-- Account popup trigger (top) -->
    <div ref="popupWrap" style="margin:16px 10px 0;position:relative">
      <!-- Popup menu -->
      <div v-if="popupOpen" :style="popupStyle">
        <div style="padding:10px 14px;border-bottom:1px solid #242424">
          <span style="font-family:'JetBrains Mono',monospace;font-size:11px;color:#666666">{{ auth.email || '—' }}</span>
        </div>
        <button v-for="item in popupItems" :key="item.label" @click="item.action"
          :style="popupItemStyle"
          @mouseenter="e => e.currentTarget.style.background = '#242424'"
          @mouseleave="e => e.currentTarget.style.background = 'transparent'">
          <AppIcon :name="item.icon" :size="14" color="#666666"/>
          {{ item.label }}
        </button>
        <div style="height:1px;background:#242424;margin:2px 0"/>
        <button @click="handleLogout"
          style="width:100%;padding:9px 14px;border:none;background:transparent;display:flex;align-items:center;gap:10px;cursor:pointer;color:#E84040;font-family:inherit;font-size:13px;font-weight:500;text-align:left;transition:background 80ms"
          @mouseenter="e => e.currentTarget.style.background = 'rgba(232,64,64,0.08)'"
          @mouseleave="e => e.currentTarget.style.background = 'transparent'">
          <AppIcon name="logout" :size="14" color="currentColor"/>
          Выйти
        </button>
      </div>

      <!-- Trigger button -->
      <button @click="popupOpen = !popupOpen"
        :style="triggerStyle"
        @mouseenter="e => { if (!popupOpen) e.currentTarget.style.background = '#161616' }"
        @mouseleave="e => { if (!popupOpen) e.currentTarget.style.background = 'transparent' }">
        <div style="display:flex;align-items:center;gap:8px;min-width:0;flex:1">
          <div style="width:24px;height:24px;border-radius:6px;background:#FF6400;flex-shrink:0;display:flex;align-items:center;justify-content:center">
            <AppIcon name="sms" :size="13" color="#FFFFFF" :stroke="1.8"/>
          </div>
          <div style="min-width:0">
            <div style="font-size:12px;font-weight:800;color:#FFFFFF;letter-spacing:-0.01em;white-space:nowrap;overflow:hidden;text-overflow:ellipsis">SMS Gateway</div>
            <div style="font-size:10px;color:#666666;margin-top:1px;white-space:nowrap;overflow:hidden;text-overflow:ellipsis">{{ auth.email || '—' }}</div>
          </div>
        </div>
        <AppIcon :name="popupOpen ? 'chevronDown' : 'chevronUp'" :size="13" color="#666666" style="flex-shrink:0"/>
      </button>
    </div>

    <!-- Navigation -->
    <nav style="padding:10px 10px 0;display:flex;flex-direction:column;gap:2px">
      <button
        v-for="item in navItems"
        :key="item.path"
        :style="getItemStyle(item.path)"
        @mouseenter="hovered = item.path"
        @mouseleave="hovered = null"
        @click="navigate(item.path)"
      >
        <span style="position:relative;flex:1">{{ item.label }}</span>
        <span
          v-if="item.badge != null && item.badge > 0"
          :style="{ fontFamily: '\'JetBrains Mono\', monospace', fontSize: '11px', color: item.badgeColor || '#3A3A3A' }"
        >{{ item.badge }}</span>
        <span style="position:relative;display:inline-flex">
          <AppIcon :name="item.icon" :size="14" :color="isActive(item.path) ? '#FFFFFF' : '#666666'" :stroke="1.6"/>
        </span>
      </button>
    </nav>

    <!-- Spacer -->
    <div style="flex:1"/>

    <!-- Secondary links -->
    <div style="padding:4px 10px 10px;display:flex;flex-direction:column">
      <button style="background:transparent;border:none;cursor:pointer;padding:6px 8px;display:flex;align-items:center;justify-content:space-between;color:#3A3A3A;font-family:inherit;font-size:12px;font-weight:500;text-align:left;transition:color 80ms"
        @mouseenter="e => e.currentTarget.style.color = '#666666'"
        @mouseleave="e => e.currentTarget.style.color = '#3A3A3A'">
        <span>документация</span>
        <AppIcon name="externalLink" :size="11" color="currentColor"/>
      </button>
    </div>

    <JbConfirm
      :open="confirmLogout"
      title="Sign out?"
      body="You will be redirected to the login screen."
      confirm-label="Sign out"
      destructive
      @cancel="confirmLogout = false"
      @confirm="doLogout"
    />
  </aside>
</template>

<script setup>
import { ref, computed, onMounted, onUnmounted } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useAuthStore } from '../../stores/auth'
import AppIcon from '../ui/AppIcon.vue'
import JbConfirm from '../ui/JbConfirm.vue'
import { emitToast } from '../../composables/useToast'

const props = defineProps({
  counts: { type: Object, default: () => ({}) },
})

const confirmLogout = ref(false)
const route = useRoute()
const router = useRouter()
const auth = useAuthStore()
const hovered = ref(null)
const popupOpen = ref(false)
const popupWrap = ref(null)

function onOutsideClick(e) {
  if (popupWrap.value && !popupWrap.value.contains(e.target)) popupOpen.value = false
}
onMounted(() => document.addEventListener('mousedown', onOutsideClick))
onUnmounted(() => document.removeEventListener('mousedown', onOutsideClick))

const navItems = computed(() => [
  { path: '/dashboard', label: 'dashboard',  icon: 'grid' },
  { path: '/sms',       label: 'сообщения',  icon: 'sms',     badge: props.counts.queue },
  { path: '/devices',   label: 'устройства', icon: 'devices', badge: props.counts.online || null, badgeColor: '#3ECF6A' },
  { path: '/api-keys',  label: 'api ключи',  icon: 'key' },
  { path: '/webhooks',  label: 'вебхуки',    icon: 'webhook' },
])

const emit = defineEmits(['open-settings'])

const popupItems = [
  { label: 'Настройки', icon: 'settings', action: () => { popupOpen.value = false; emit('open-settings') } },
  { label: 'Документация', icon: 'externalLink', action: () => { popupOpen.value = false } },
]

const isActive = (path) => route.path === path || route.path.startsWith(path + '/')

function getItemStyle(path) {
  const active = isActive(path)
  const hover = hovered.value === path && !active
  return {
    width: '100%',
    padding: '9px 12px',
    border: 'none',
    borderRadius: '10px',
    background: active ? '#191919' : (hover ? '#161616' : 'transparent'),
    display: 'flex',
    alignItems: 'center',
    gap: '8px',
    cursor: 'pointer',
    color: active ? '#FFFFFF' : '#666666',
    fontFamily: 'inherit',
    fontSize: '13px',
    fontWeight: active ? 700 : 400,
    textAlign: 'left',
    boxSizing: 'border-box',
    transition: 'background 80ms, color 80ms',
  }
}

function navigate(path) {
  router.push(path)
}

const triggerStyle = computed(() => ({
  width: '100%',
  padding: '10px 12px',
  borderRadius: '10px',
  border: '1px solid #2E2E2E',
  background: popupOpen.value ? '#161616' : 'transparent',
  cursor: 'pointer',
  textAlign: 'left',
  fontFamily: 'inherit',
  display: 'flex',
  alignItems: 'center',
  justifyContent: 'space-between',
  gap: '8px',
  transition: 'background 100ms',
}))

const popupStyle = {
  position: 'absolute',
  top: 'calc(100% + 6px)',
  left: 0,
  right: 0,
  background: '#202020',
  border: '1px solid #2E2E2E',
  borderRadius: '12px',
  boxShadow: '0 16px 48px rgba(0,0,0,0.6)',
  overflow: 'hidden',
  zIndex: 50,
}

const popupItemStyle = {
  width: '100%',
  padding: '9px 14px',
  border: 'none',
  background: 'transparent',
  display: 'flex',
  alignItems: 'center',
  gap: '10px',
  cursor: 'pointer',
  color: '#FFFFFF',
  fontFamily: 'inherit',
  fontSize: '13px',
  fontWeight: 500,
  textAlign: 'left',
  transition: 'background 80ms',
}

async function handleLogout() {
  popupOpen.value = false
  confirmLogout.value = true
}

async function doLogout() {
  confirmLogout.value = false
  try {
    await auth.signOut()
    emitToast({ text: 'Signed out' })
    router.push('/auth')
  } catch {
    emitToast({ text: 'Sign out failed', kind: 'error' })
  }
}
</script>
