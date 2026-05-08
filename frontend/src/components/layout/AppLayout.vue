<template>
  <div style="height:100%;display:flex;flex-direction:column;background:#0F172A">

    <div style="flex:1;display:flex;min-height:0">
      <AppSidebar :counts="sidebarCounts"/>

      <div style="flex:1;display:flex;flex-direction:column;min-width:0">
        <!-- Topbar -->
        <div style="height:40px;flex-shrink:0;background:#0F172A;border-bottom:1px solid #2B313A;display:flex;align-items:center;padding:0 12px;gap:12px">
          <div style="flex:1;display:flex;align-items:center;gap:4px;font-size:12px;color:#8A9199;font-weight:500">
            <template v-for="(crumb, i) in crumbs" :key="i">
              <AppIcon v-if="i > 0" name="chevronRight" :size="11" color="#5C6370" :style="{ margin: '0 2px' }"/>
              <span :style="{ color: i === crumbs.length - 1 ? '#DCDCDC' : '#8A9199' }">{{ crumb }}</span>
            </template>
          </div>
        </div>

        <!-- Page content -->
        <main style="flex:1;overflow:hidden;display:flex;flex-direction:column;min-height:0">
          <RouterView/>
        </main>
      </div>
    </div>

    <!-- Statusbar -->
    <div style="height:24px;flex-shrink:0;background:#0A0E14;border-top:1px solid #2B313A;display:flex;align-items:center;gap:14px;padding:0 12px;font-family:'JetBrains Mono',monospace;font-size:11px;color:#8A9199;letter-spacing:0.01em">
      <span style="display:inline-flex;align-items:center;gap:5px">
        <AppIcon name="smartphone" :size="11" color="currentColor"/>
        {{ stats.online }}/{{ stats.total }} online
      </span>
      <span style="color:#5C6370">·</span>
      <span style="display:inline-flex;align-items:center;gap:5px">
        <AppIcon name="zap" :size="11" color="currentColor"/>
        {{ stats.queue }} in queue
      </span>
      <span style="color:#5C6370">·</span>
      <span style="display:inline-flex;align-items:center;gap:5px">
        <AppIcon name="clock" :size="11" color="currentColor"/>
        avg {{ stats.avg }}
      </span>
      <span style="flex:1"/>
      <span>v1.0.0</span>
    </div>

    <ToastHost/>
  </div>
</template>

<script setup>
import { computed, onMounted } from 'vue'
import { useRoute } from 'vue-router'
import { useDevicesStore } from '../../stores/devices'
import AppSidebar from './AppSidebar.vue'
import AppIcon from '../ui/AppIcon.vue'
import ToastHost from '../ui/ToastHost.vue'

const route = useRoute()
const devicesStore = useDevicesStore()

const ROUTE_LABELS = {
  dashboard: 'Dashboard',
  devices:   'Devices',
  sms:       'SMS',
  'api-keys': 'API Keys',
}

const crumbs = computed(() => {
  const name = route.name
  if (name === 'device-detail') {
    const id = route.params.id
    const dev = devicesStore.devices.find(d => d.device_id === id)
    return ['Devices', dev?.name || '...']
  }
  return name && ROUTE_LABELS[name] ? [ROUTE_LABELS[name]] : []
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
