<template>
  <aside ref="root" style="width:220px;flex-shrink:0;background:var(--bg-base);border-right:1px solid var(--border-sub);display:flex;flex-direction:column;height:100%;position:relative">

    <!-- Account popup trigger (top) -->
    <div ref="popupWrap" style="padding:6px 8px;height:48px;box-sizing:border-box;border-bottom:1px solid var(--border-sub);position:relative">
      <!-- Popup menu -->
      <div v-if="popupOpen" :style="popupStyle">
        <div style="padding:10px 14px;border-bottom:1px solid var(--border-sub)">
          <span style="font-family:'JetBrains Mono',monospace;font-size:11px;color:var(--fg-muted)">{{ auth.email || '—' }}</span>
        </div>
        <button v-for="item in popupItems" :key="item.label" @click="item.action"
          :style="popupItemStyle"
          @mouseenter="e => e.currentTarget.style.background = 'var(--row-hover)'"
          @mouseleave="e => e.currentTarget.style.background = 'transparent'">
          <AppIcon :name="item.icon" :size="14" color="var(--fg-muted)"/>
          {{ item.label }}
          <KeyHint v-if="item.hk" :id="item.hk" style="margin-left:auto"/>
        </button>
        <div style="height:1px;background:var(--row-hover);margin:2px 0"/>
        <button @click="handleLogout"
          style="width:100%;padding:9px 14px;border:none;background:transparent;display:flex;align-items:center;gap:10px;cursor:pointer;color:var(--sem-error);font-family:inherit;font-size:13px;font-weight:500;text-align:left;transition:background 80ms"
          @mouseenter="e => e.currentTarget.style.background = 'rgba(232,64,64,0.08)'"
          @mouseleave="e => e.currentTarget.style.background = 'transparent'">
          <AppIcon name="logout" :size="14" color="currentColor"/>
          Выйти
          <KeyHint id="nav.logout" style="margin-left:auto"/>
        </button>
      </div>

      <!-- Trigger button -->
      <button ref="accBtn" @click="popupOpen = !popupOpen"
        :style="triggerStyle"
        @mouseenter="e => { if (!popupOpen) e.currentTarget.style.background = 'var(--bg-editor)' }"
        @mouseleave="e => { if (!popupOpen) e.currentTarget.style.background = 'transparent' }">
        <div style="display:flex;align-items:center;gap:8px;min-width:0;flex:1">
          <AppLogo :size="24"/>
          <div style="min-width:0">
            <div style="font-size:12px;font-weight:800;color:var(--fg);letter-spacing:-0.01em;white-space:nowrap;overflow:hidden;text-overflow:ellipsis">SMS Gateway</div>
            <div style="font-size:10px;color:var(--fg-muted);margin-top:1px;white-space:nowrap;overflow:hidden;text-overflow:ellipsis">{{ auth.email || '—' }}</div>
          </div>
        </div>
        <AppIcon :name="popupOpen ? 'chevronDown' : 'chevronUp'" :size="13" color="var(--fg-muted)" style="flex-shrink:0"/>
      </button>
    </div>

    <!-- Navigation -->
    <nav style="padding:10px 8px 0;display:flex;flex-direction:column;gap:2px">
      <button
        v-for="item in navItems"
        :key="item.path"
        class="az-nav"
        :title="'Перейти: ' + hotkeyText(item.hk)"
        :style="getItemStyle(item.path)"
        @mouseenter="hovered = item.path"
        @mouseleave="hovered = null"
        @click="navigate(item.path)"
      >
        <span v-if="isActive(item.path)" style="position:absolute;left:0;top:0;bottom:0;width:3px;background:var(--accent)"/>
        <span style="position:relative;flex:1">{{ item.label }}</span>
        <KeyHint :id="item.hk" class="az-nav-kh" style="margin-right:2px"/>
        <span
          v-if="item.badge != null && item.badge > 0"
          :style="{ fontFamily: '\'JetBrains Mono\', monospace', fontSize: '11px', color: item.badgeColor || 'var(--fg-muted)' }"
        >{{ item.badge }}</span>
        <span style="position:relative;display:inline-flex">
          <AppIcon :name="item.icon" :size="14" :color="isActive(item.path) ? 'var(--accent)' : 'var(--fg-muted)'" :stroke="1.6"/>
        </span>
      </button>
    </nav>

    <!-- Spacer -->
    <div style="flex:1"/>

    <!-- Secondary links -->
    <div style="padding:6px 10px;border-top:1px solid var(--border-sub);display:flex;flex-direction:column">
      <button style="background:transparent;border:none;cursor:pointer;padding:6px 8px;display:flex;align-items:center;justify-content:space-between;color:var(--fg-muted);font-family:inherit;font-size:12px;font-weight:500;text-align:left;transition:color 80ms"
        @mouseenter="e => e.currentTarget.style.color = 'var(--fg)'"
        @mouseleave="e => e.currentTarget.style.color = 'var(--fg-muted)'">
        <span>документация</span>
        <AppIcon name="externalLink" :size="11" color="currentColor"/>
      </button>
    </div>

    <JbConfirm
      :open="confirmLogout"
      title="Выйти из системы?"
      body="Вы будете перенаправлены на экран входа."
      confirm-label="Выйти"
      cancel-label="Отмена"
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
import AppLogo from '../ui/AppLogo.vue'
import JbConfirm from '../ui/JbConfirm.vue'
import KeyHint from '../hotkeys/KeyHint.vue'
import { useHotkey, useEscLayer, hotkeyText } from '../../composables/hotkeys'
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
const root = ref(null)    // <aside ref="root">
const accBtn = ref(null)  // кнопка-триггер меню аккаунта

function onOutsideClick(e) {
  if (popupWrap.value && !popupWrap.value.contains(e.target)) popupOpen.value = false
}
onMounted(() => document.addEventListener('mousedown', onOutsideClick))
onUnmounted(() => document.removeEventListener('mousedown', onOutsideClick))

const navItems = computed(() => [
  { hk: 'nav.dashboard', path: '/dashboard', label: 'dashboard',  icon: 'grid' },
  { hk: 'nav.sms', path: '/sms',       label: 'сообщения',  icon: 'sms',     badge: props.counts.queue },
  { hk: 'nav.devices', path: '/devices',   label: 'устройства', icon: 'devices', badge: props.counts.online || null, badgeColor: 'var(--sem-success)' },
  { hk: 'nav.apikeys', path: '/api-keys',  label: 'api ключи',  icon: 'key' },
  { hk: 'nav.webhooks', path: '/webhooks',  label: 'вебхуки',    icon: 'webhook' },
])

const emit = defineEmits(['open-settings'])

useHotkey('nav.account', () => { popupOpen.value = !popupOpen.value }, { el: accBtn })
useHotkey('nav.logout', () => { confirmLogout.value = true }, { el: root })
useEscLayer(popupOpen, () => { popupOpen.value = false })

const popupItems = [
  { label: 'Настройки', hk: 'settings', icon: 'settings', action: () => { popupOpen.value = false; emit('open-settings') } },
]

const isActive = (path) => route.path === path || route.path.startsWith(path + '/')

function getItemStyle(path) {
  const active = isActive(path)
  const hover = hovered.value === path && !active
  return {
    width: '100%',
    padding: '8px 12px',
    position: 'relative',
    overflow: 'hidden',
    border: 'none',
    borderRadius: '6px',
    background: (active || hover) ? 'var(--row-hover)' : 'transparent',
    display: 'flex',
    alignItems: 'center',
    gap: '8px',
    cursor: 'pointer',
    color: (active || hover) ? 'var(--fg)' : 'var(--fg-muted)',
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
  height: '36px',
  padding: '0 8px',
  borderRadius: '6px',
  border: '1px solid transparent',
  background: popupOpen.value ? 'var(--bg-editor)' : 'transparent',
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
  background: 'var(--bg-card)',
  border: '1px solid var(--border-str)',
  borderRadius: '4px',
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
  color: 'var(--fg)',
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
