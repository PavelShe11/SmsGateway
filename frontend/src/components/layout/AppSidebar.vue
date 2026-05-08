<template>
  <aside style="width:220px;flex-shrink:0;background:#0B1120;border-right:1px solid #2B313A;display:flex;flex-direction:column;height:100%">

    <!-- Logo -->
    <div style="height:40px;padding:0 12px;border-bottom:1px solid #2B313A;display:flex;align-items:center;gap:8px;flex-shrink:0">
      <div style="width:22px;height:22px;border-radius:4px;background:#38BDF8;display:flex;align-items:center;justify-content:center;flex-shrink:0">
        <AppIcon name="sms" :size="13" color="#0B1120" :stroke="1.8"/>
      </div>
      <span style="font-size:12px;font-weight:700;color:#DCDCDC;letter-spacing:-0.01em">SMS Gateway</span>
    </div>

    <!-- Navigation -->
    <nav style="flex:1;padding:8px 0;display:flex;flex-direction:column">
      <button
        v-for="item in navItems"
        :key="item.path"
        :style="getItemStyle(item.path)"
        @mouseenter="hovered = item.path"
        @mouseleave="hovered = null"
        @click="navigate(item.path)"
      >
        <span v-if="isActive(item.path)" style="position:absolute;left:0;top:0;bottom:0;width:2px;background:#38BDF8"/>
        <span v-if="isActive(item.path)" style="position:absolute;inset:0;background:#214283;opacity:0.35;pointer-events:none"/>
        <span style="position:relative;display:inline-flex">
          <AppIcon :name="item.icon" :size="14" :color="isActive(item.path) ? '#38BDF8' : '#8A9199'" :stroke="1.6"/>
        </span>
        <span style="position:relative;flex:1">{{ item.label }}</span>
        <span
          v-if="item.badge != null && item.badge > 0"
          style="position:relative"
          :style="{ fontFamily: '\'JetBrains Mono\', monospace', fontSize: '11px', color: item.badgeColor || '#5C6370' }"
        >{{ item.badge }}</span>
      </button>
    </nav>

    <!-- User footer -->
    <div style="border-top:1px solid #2B313A;padding:8px 10px;display:flex;align-items:center;gap:8px;flex-shrink:0">
      <div style="width:22px;height:22px;border-radius:4px;background:#2A2F36;color:#DCDCDC;display:flex;align-items:center;justify-content:center;font-size:11px;font-weight:700;flex-shrink:0">
        {{ avatarLetter }}
      </div>
      <div style="flex:1;min-width:0">
        <div style="font-size:11px;font-weight:600;color:#DCDCDC;overflow:hidden;text-overflow:ellipsis;white-space:nowrap">
          {{ auth.email || '—' }}
        </div>
      </div>
      <button
        :style="logoutBtnStyle"
        @mouseenter="logoutHovered = true"
        @mouseleave="logoutHovered = false"
        @click="confirmLogout = true"
        title="Sign out"
      >
        <AppIcon name="logout" :size="13" color="currentColor" :stroke="1.6"/>
      </button>
    </div>

    <JbConfirm
      :open="confirmLogout"
      title="Sign out?"
      body="You will be redirected to the login screen."
      confirm-label="Sign out"
      destructive
      @cancel="confirmLogout = false"
      @confirm="handleLogout"
    />

  </aside>
</template>

<script setup>
import { ref, computed } from 'vue'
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
const logoutHovered = ref(false)

const navItems = computed(() => [
  { path: '/dashboard', label: 'Dashboard', icon: 'grid' },
  { path: '/sms',       label: 'SMS',       icon: 'sms',     badge: props.counts.queue },
  { path: '/devices',   label: 'Devices',   icon: 'devices', badge: props.counts.online || null, badgeColor: '#6A8759' },
  { path: '/api-keys',  label: 'API Keys',  icon: 'key' },
])

const isActive = (path) => route.path === path || route.path.startsWith(path + '/')

function getItemStyle(path) {
  const active = isActive(path)
  const hover = hovered.value === path && !active
  return {
    position: 'relative',
    height: '28px',
    padding: '0 12px 0 14px',
    border: 'none',
    background: hover ? '#2A2F36' : 'transparent',
    display: 'flex',
    alignItems: 'center',
    gap: '8px',
    cursor: 'pointer',
    color: active ? '#DCDCDC' : '#8A9199',
    fontFamily: 'inherit',
    fontSize: '12px',
    fontWeight: active ? 600 : 500,
    textAlign: 'left',
    width: '100%',
    boxSizing: 'border-box',
    transition: 'background 0.1s',
  }
}

function navigate(path) {
  router.push(path)
}

const logoutBtnStyle = computed(() => ({
  border: 'none',
  background: logoutHovered.value ? '#2A2F36' : 'transparent',
  color: logoutHovered.value ? '#DCDCDC' : '#8A9199',
  cursor: 'pointer',
  padding: '4px',
  borderRadius: '3px',
  display: 'inline-flex',
  alignItems: 'center',
  transition: 'background 0.1s, color 0.1s',
  flexShrink: 0,
}))

const avatarLetter = computed(() => {
  const e = auth.email || ''
  return e.charAt(0).toUpperCase() || '?'
})

async function handleLogout() {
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
