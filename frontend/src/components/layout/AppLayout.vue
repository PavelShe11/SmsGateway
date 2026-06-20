<template>
  <div style="height:100%;display:flex;flex-direction:column;background:#0C0C0C">

    <div style="flex:1;display:flex;min-height:0;overflow:hidden">

      <!-- Desktop sidebar -->
      <div class="az-sidebar-desktop" style="display:flex">
        <AppSidebar :counts="sidebarCounts" @open-settings="settingsOpen = true"/>
      </div>

      <!-- Mobile drawer -->
      <div class="az-sidebar-mobile" :style="{
        position:'fixed', top:0, bottom:0, left:0,
        width:'260px', zIndex:91, display:'flex',
        transform: drawerOpen ? 'translateX(0)' : 'translateX(-260px)',
        transition:'transform 0.28s cubic-bezier(0.4,0,0.2,1)',
      }">
        <AppSidebar :counts="sidebarCounts" @open-settings="onSettingsFromDrawer"/>
      </div>

      <!-- Content wrapper (panel + statusbar) -->
      <div :style="{
        flex:1, minWidth:0, display:'flex', flexDirection:'column',
        transform: drawerOpen ? 'translateX(260px)' : 'translateX(0)',
        transition:'transform 0.28s cubic-bezier(0.4,0,0.2,1)',
      }">
        <!-- Raised content panel -->
        <div class="az-content-panel" style="flex:1;display:flex;flex-direction:column;min-width:0;min-height:0;margin:20px 8px 8px 0;background:#191919;border-radius:12px;overflow:hidden;position:relative">
          <!-- Topbar -->
          <div style="height:48px;flex-shrink:0;background:#191919;border-bottom:1px solid #242424;display:flex;align-items:center;padding:0 14px;gap:10px">
            <button class="az-menu-btn" @click="drawerOpen = !drawerOpen"
              style="display:none;width:32px;height:32px;border:none;background:transparent;border-radius:8px;align-items:center;justify-content:center;color:#FFFFFF;flex-shrink:0;cursor:pointer"
              @mouseenter="e => e.currentTarget.style.background = '#242424'"
              @mouseleave="e => e.currentTarget.style.background = 'transparent'">
              <AppIcon :name="drawerOpen ? 'x' : 'menu'" :size="18" color="currentColor"/>
            </button>
            <!-- device-detail breadcrumb: [< устройства] / Title -->
            <template v-if="topbar.shortId">
              <button class="az-back-crumb" @click="router.push('/devices')">
                <AppIcon name="chevronLeft" :size="14" color="currentColor"/>
                устройства
              </button>
              <span style="font-size:16px;color:#3A3A3A;font-weight:300;flex-shrink:0">/</span>
              <span style="font-size:18px;font-weight:900;color:#FFFFFF;letter-spacing:-0.02em;white-space:nowrap;overflow:hidden;text-overflow:ellipsis">{{ topbar.title }}</span>
              <span style="flex:1"/>
              <span style="font-family:'JetBrains Mono',monospace;font-size:12px;font-weight:600;color:#666666;flex-shrink:0">{{ topbar.shortId }}</span>
              <span v-if="topbar.isOnline !== null" style="display:inline-flex;align-items:center;gap:5px;flex-shrink:0">
                <span :style="{ width:'7px', height:'7px', borderRadius:'50%', background: topbar.isOnline ? '#3ECF6A' : '#666666' }"/>
                <span :style="{ fontFamily:'\'JetBrains Mono\',monospace', fontSize:'12px', fontWeight:600, color: topbar.isOnline ? '#3ECF6A' : '#666666' }">{{ topbar.isOnline ? 'online' : 'offline' }}</span>
              </span>
            </template>

            <!-- normal left title -->
            <div v-else style="flex:1;display:flex;align-items:baseline;gap:8px;min-width:0">
              <span v-if="topbar.italic" style="font-size:13px;font-style:italic;color:#666666;font-weight:500;white-space:nowrap">{{ topbar.italic }}</span>
              <span v-if="topbar.title" style="font-size:18px;font-weight:900;color:#FFFFFF;letter-spacing:-0.02em;white-space:nowrap;overflow:hidden;text-overflow:ellipsis">{{ topbar.title }}</span>
            </div>

            <!-- portal for page-level topbar actions (e.g. AutoRefreshControl) -->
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

        <!-- Statusbar (transparent, blends with base) -->
        <div class="az-statusbar" style="height:26px;flex-shrink:0;background:transparent;display:flex;align-items:center;gap:16px;padding:0 14px;font-family:'JetBrains Mono',monospace;font-size:11px;color:#666666">
          <span style="display:inline-flex;align-items:center;gap:5px">
            <span style="width:6px;height:6px;border-radius:50%;background:#3ECF6A"/>
            {{ stats.online }}/{{ stats.total }} online
          </span>
          <span style="color:#3A3A3A">·</span>
          <span>{{ stats.queue }} in queue</span>
          <span style="color:#3A3A3A">·</span>
          <span>avg {{ stats.avg }}</span>
          <span style="flex:1"/>
          <span>v1.0.0</span>
        </div>
      </div>
    </div>

    <SettingsModal :open="settingsOpen" @close="settingsOpen = false"/>
    <ToastHost/>
  </div>
</template>

<script setup>
import { ref, computed, onMounted, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useDevicesStore } from '../../stores/devices'
import AppSidebar from './AppSidebar.vue'
import AppIcon from '../ui/AppIcon.vue'
import ToastHost from '../ui/ToastHost.vue'
import SettingsModal from '../ui/SettingsModal.vue'

const route = useRoute()
const router = useRouter()
const devicesStore = useDevicesStore()
const settingsOpen = ref(false)
const drawerOpen = ref(false)

watch(() => route.fullPath, () => { drawerOpen.value = false })

function onSettingsFromDrawer() {
  drawerOpen.value = false
  settingsOpen.value = true
}

const ROUTE_META = {
  dashboard:     { italic: 'обзор',     title: 'Dashboard' },
  sms:           { italic: 'сообщения', title: 'SMS' },
  devices:       { italic: 'управление', title: 'Устройства' },
  'api-keys':    { italic: 'доступ',    title: 'API Ключи' },
}

const topbar = computed(() => {
  const name = route.name
  if (name === 'device-detail') {
    const id = route.params.id
    const dev = devicesStore.devices.find(d => d.device_id === id)
    return {
      italic: 'устройства',
      title: dev?.name || '...',
      shortId: '#' + String(id || '').slice(0, 6),
      isOnline: dev ? dev.is_online : null,
    }
  }
  return ROUTE_META[name] || { italic: '', title: '' }
})

const stats = computed(() => {
  const online = devicesStore.devices.filter(d => d.is_online).length
  const total = devicesStore.devices.length
  const queue = devicesStore.devices.reduce((s, d) => s + (d.queue ?? 0), 0)
  return { online, total, queue, avg: '—' }
})

const sidebarCounts = computed(() => ({
  online: stats.value.online,
  queue:  stats.value.queue,
}))

onMounted(() => {
  if (!devicesStore.devices.length) devicesStore.fetchDevices()
})
</script>
