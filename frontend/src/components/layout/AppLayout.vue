<template>
  <div style="height:100%;display:flex;flex-direction:column;background:var(--bg-base)">

    <div style="flex:1;display:flex;min-height:0;overflow:hidden">

      <!-- Desktop sidebar -->
      <div class="az-sidebar-desktop" :style="{ display: 'flex', position: 'relative', flexShrink: 0, width: sidebarWidth + 'px' }">
        <AppSidebar @open-settings="settingsOpen = true"/>
        <ResizeHandle v-model="sidebarWidth" :min="180" :max="360" :label="uiText.layout.sidebarWidth" style="position:absolute;right:-4px;top:0;bottom:0;width:8px"/>
      </div>

      <!-- Mobile drawer -->
      <div class="az-sidebar-mobile" :style="{
        position:'fixed', top:0, bottom:0, left:0,
        width:'220px', zIndex:91, display:'flex',
        transform: drawerOpen ? 'translateX(0)' : 'translateX(-220px)',
        transition:'transform 0.28s cubic-bezier(0.4,0,0.2,1)',
      }">
        <AppSidebar @open-settings="onSettingsFromDrawer"/>
      </div>

      <!-- Content wrapper (panel + statusbar) -->
      <div :style="{
        flex:1, minWidth:0, display:'flex', flexDirection:'column',
        transform: drawerOpen ? 'translateX(220px)' : 'translateX(0)',
        transition:'transform 0.28s cubic-bezier(0.4,0,0.2,1)',
      }">
        <!-- Content panel (flat) -->
        <div class="az-content-panel" style="flex:1;display:flex;flex-direction:column;min-width:0;min-height:0;background:var(--bg-page);overflow:hidden;position:relative">
          <!-- Topbar -->
          <div ref="topbarEl" class="az-topbar" style="height:48px;flex-shrink:0;background:var(--bg-base);border-bottom:1px solid var(--border-sub);display:flex;align-items:center;padding:0 20px;gap:10px;min-width:0;overflow:hidden">
            <button class="az-menu-btn" @click="drawerOpen = !drawerOpen"
              style="display:none;width:32px;height:32px;border:none;background:transparent;border-radius:8px;align-items:center;justify-content:center;color:var(--fg);flex-shrink:0;cursor:pointer"
              @mouseenter="e => e.currentTarget.style.background = 'var(--row-hover)'"
              @mouseleave="e => e.currentTarget.style.background = 'transparent'">
              <AppIcon :name="drawerOpen ? 'x' : 'menu'" :size="18" color="currentColor"/>
            </button>
            <!-- device-detail breadcrumb: [←] / Title ... [shortId] [●online] [actions] -->
            <template v-if="topbar.shortId">
              <HkButton hk="ctx.back" class="az-back-crumb" :title="uiText.common.backToDevices" :aria-label="uiText.common.backDevicesLabel" @click="router.push('/devices')">
                <AppIcon name="chevronLeft" :size="15" color="currentColor"/><span class="az-back-label">{{ uiText.layout.deviceBreadcrumb }}<KeyHint id="ctx.back" class="az-rk" style="margin-left:6px"/></span>
              </HkButton>
              <span class="az-crumb-sep" style="color:var(--fg-disabled);font-size:17px;font-weight:300;flex-shrink:0">/</span>
              <div id="az-topbar-title" style="flex:1 1 60px;min-width:0;overflow:hidden"/>
              <span class="az-device-short-id" style="font-family:'JetBrains Mono',monospace;font-size:12px;font-weight:600;color:var(--fg-muted);flex-shrink:0;white-space:nowrap">{{ topbar.shortId }}</span>
              <span v-if="topbar.isOnline !== null" style="display:inline-flex;align-items:center;gap:5px;flex-shrink:0">
                <span :style="{ width:'7px', height:'7px', borderRadius:'50%', flexShrink:0, background: topbar.isOnline ? 'var(--sem-success)' : 'var(--fg-muted)' }"/>
                <span v-if="topbarW >= 580" :style="{ fontFamily:'\'JetBrains Mono\',monospace', fontSize:'12px', fontWeight:600, color: topbar.isOnline ? 'var(--sem-success)' : 'var(--fg-muted)', whiteSpace:'nowrap' }">{{ topbar.isOnline ? uiText.common.online : uiText.common.offline }}</span>
              </span>
            </template>

            <!-- normal left title -->
            <div v-else style="flex:1;display:flex;align-items:baseline;gap:8px;min-width:0">
              <span v-if="topbar.italic" style="font-size:13px;font-style:italic;color:var(--fg-muted);font-weight:500;white-space:nowrap;flex-shrink:0">{{ topbar.italic }}</span>
              <span v-if="topbar.title" style="font-size:16px;font-weight:800;color:var(--fg);letter-spacing:-0.02em;white-space:nowrap;overflow:hidden;text-overflow:ellipsis;min-width:0">{{ topbar.title }}</span>
            </div>

            <!-- portal for page-level topbar actions -->
            <div id="az-topbar-extra" style="display:contents"/>
          </div>

          <!-- Page content -->
          <main style="flex:1;overflow:hidden;display:flex;flex-direction:column;min-height:0">
            <RouterView/>
          </main>

          <!-- Dim overlay when drawer open -->
          <div @click="drawerOpen = false" :style="{
            position:'absolute', inset:0, zIndex:10,
            background:'rgba(0,0,0,0.45)',
            opacity: drawerOpen ? 1 : 0,
            pointerEvents: drawerOpen ? 'auto' : 'none',
            transition:'opacity 0.28s cubic-bezier(0.4,0,0.2,1)',
          }"/>
        </div>

        <!-- Statusbar -->
        <div class="az-statusbar" style="height:26px;flex-shrink:0;background:var(--bg-base);border-top:1px solid var(--border-sub);display:flex;align-items:center;gap:16px;padding:0 14px;font-family:'JetBrains Mono',monospace;font-size:11px;color:var(--fg-muted)">
          <span style="display:inline-flex;align-items:center;gap:5px">
            <span style="width:6px;height:6px;border-radius:50%;background:var(--sem-success)"/>
            {{ uiText.layout.onlineCount(summary.online, summary.total) }}
          </span>
          <span style="color:var(--fg-disabled)">·</span>
          <span>{{ uiText.layout.queueCount(summary.total_queue) }}</span>
          <span style="flex:1"/>
          <span>{{ uiText.layout.version }}</span>
        </div>
      </div>
    </div>

    <SettingsModal :open="settingsOpen" @close="settingsOpen = false"/>
    <ToastHost/>
  </div>
</template>

<script setup>
import { uiText } from '../../resources/uiText.js'
import { ref, computed, onMounted, onBeforeUnmount, watch, provide, readonly } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useDevicesStore } from '../../stores/devices'
import { useStatsStore } from '../../stores/stats'
import AppSidebar from './AppSidebar.vue'
import ResizeHandle from '../ui/ResizeHandle.vue'
import { useStoredNumber } from '../../composables/useStoredNumber'
import AppIcon from '../ui/AppIcon.vue'
import HkButton from '../hotkeys/HkButton.vue'
import KeyHint from '../hotkeys/KeyHint.vue'
import { useHotkey } from '../../composables/hotkeys'
import { useChangeTracking, useScreenData } from '../../composables/useScreenData'
import ToastHost from '../ui/ToastHost.vue'
import SettingsModal from '../ui/SettingsModal.vue'

const route = useRoute()
const router = useRouter()
const devicesStore = useDevicesStore()
const statsStore = useStatsStore()
// До экранов: setup оболочки идёт раньше setup экранов, и на одно событие изменение
// отмечается раньше, чем экран успеет перечитаться (см. useScreenData).
useChangeTracking()
const settingsOpen = ref(false)
const drawerOpen = ref(false)
const sidebarWidth = useStoredNumber('layout.sidebarWidth', 220, 180, 360)

const topbarEl = ref(null)
const topbarW  = ref(1000)
provide('topbarW', readonly(topbarW))

let resizeObs = null

const NAV = { dashboard: '/dashboard', sms: '/sms', devices: '/devices', apikeys: '/api-keys', webhooks: '/webhooks' }
Object.entries(NAV).forEach(([id, path]) =>
  useHotkey('nav.' + id, () => router.push(path), { enabled: () => route.path !== path })
)
useHotkey('settings', () => { settingsOpen.value = true })

watch(() => route.fullPath, () => { drawerOpen.value = false })

function onSettingsFromDrawer() {
  drawerOpen.value = false
  settingsOpen.value = true
}

const ROUTE_META = {
  dashboard:  { italic: uiText.layout.overview,      title: uiText.common.dashboardTitle },
  sms:        { italic: uiText.layout.messagesSection,  title: uiText.common.sms },
  devices:    { italic: uiText.layout.management, title: uiText.common.devices },
  'api-keys': { italic: uiText.layout.access,     title: uiText.layout.apiKeysTitle },
  webhooks:   { italic: uiText.layout.integrations, title: uiText.common.webhooks },
}

const topbar = computed(() => {
  const name = route.name
  if (name === 'device-detail') {
    const id = route.params.id
    const dev = devicesStore.details[id]
    return {
      italic: uiText.layout.deviceBreadcrumb,
      title: dev?.name || uiText.common.pendingValue,
      shortId: '#' + String(id || '').slice(0, 6),
      isOnline: dev ? dev.is_online : null,
    }
  }
  return ROUTE_META[name] || { italic: '', title: '' }
})

// Сводка статус-бара. На дашборде она приходит с его запросом устройств, вне дашборда —
// отдельным запросом без списка.
useScreenData({
  key: 'statusbar',
  kinds: ['device', 'sms'],
  active: () => route.name !== 'dashboard',
  hasData: () => statsStore.summary != null,
  load: () => statsStore.fetchSummary(),
})
const summary = computed(() => statsStore.summary ?? { online: 0, total: 0, total_queue: 0 })

onMounted(() => {
  resizeObs = new ResizeObserver(([e]) => { topbarW.value = e.contentRect.width })
  if (topbarEl.value) resizeObs.observe(topbarEl.value)
})

onBeforeUnmount(() => { resizeObs?.disconnect() })
</script>
