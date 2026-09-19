<template>
  <div style="flex:1;overflow-y:auto;overflow-x:hidden;background:#191919;color:#FFFFFF;padding:16px;display:flex;flex-direction:column;gap:16px">

    <!-- KPI grid: 7 statuses -->
    <div>
      <SectionHead>
        Outgoing — by status
        <template #right>
          <div style="display:flex;align-items:center;gap:8px">
            <PeriodSwitch :modelValue="stats.period" :options="periodOptions" @update:modelValue="stats.setPeriod($event)"/>
            <AutoRefreshControl v-if="degraded" storageKey="dashboard" @refresh="refreshAll()"/>
          </div>
        </template>
      </SectionHead>
      <div class="az-grid-7">
        <KpiTile
          v-for="s in statusKpis"
          :key="s.id"
          :label="s.label"
          :value="s.value"
          :delta="s.delta"
          :icon="s.icon"
        />
      </div>
    </div>

    <!-- Incoming + Devices summary -->
    <div class="az-grid-1-2">
      <div>
        <SectionHead>Incoming</SectionHead>
        <div style="background:#202020;border:1px solid #242424;border-radius:10px;padding:14px 16px;display:flex;flex-direction:column;gap:8px">
          <div style="display:flex;align-items:center;gap:8px;color:#666666;font-size:11px;text-transform:uppercase;font-weight:600;letter-spacing:0.06em">
            <AppIcon name="inbox" :size="12" color="currentColor"/> Received in {{ stats.period }}
          </div>
          <div style="font-family:'JetBrains Mono',monospace;font-size:28px;color:#FFFFFF;line-height:1;font-feature-settings:'tnum'">
            {{ incomingCount.toLocaleString() }}
          </div>
        </div>
      </div>
      <div>
        <SectionHead>Devices</SectionHead>
        <div class="az-grid-4">
          <KpiTile
            label="Online"
            :value="`${devicesOnline} / ${devicesTotal}`"
            gutter="#3ECF6A"
            icon="smartphone"
            :sub="`${devicesTotal - devicesOnline} offline`"
          />
          <KpiTile
            label="Total queue"
            :value="totalQueue"
            gutter="#F59E0B"
            icon="zap"
            :sub="`across ${devicesWithQueue} devices`"
          />
          <KpiTile
            label="Held"
            :value="heldBacklog"
            gutter="#38BDF8"
            icon="clock"
            sub="ждут возврата якоря"
          />
          <KpiTile
            label="Min battery"
            :value="minBatteryDisplay"
            :gutter="minBatteryColor"
            icon="battery"
            :sub="minBatteryDevice"
          />
        </div>
      </div>
    </div>

    <!-- Recent SMS + Devices list (desktop) -->
    <div class="az-grid-2-1 az-dash-split-desktop" style="flex:1;min-height:0">
      <div style="display:flex;flex-direction:column;min-height:0">
        <SectionHead>
          Recent SMS
          <template #right>
            <button @click="$router.push('/sms')" style="background:transparent;border:none;color:#FF6400;font-size:11px;font-family:inherit;font-weight:600;cursor:pointer">Все сообщения →</button>
          </template>
        </SectionHead>
        <DashboardRecentSms :recent-sms="recentSms"/>
      </div>

      <div style="display:flex;flex-direction:column;min-height:0">
        <SectionHead>Устройства</SectionHead>
        <DashboardDeviceList :devices="devicesStore.devices"/>
      </div>
    </div>

    <!-- Recent SMS + Devices list (mobile) -->
    <div class="az-dash-split-mobile">
      <TabStrip v-model="mobileTab" :tabs="mobileTabs"/>
      <div style="display:flex;flex-direction:column;min-height:320px;margin-top:8px;flex:1">
        <DashboardRecentSms v-if="mobileTab === 'sms'" :recent-sms="recentSms"/>
        <DashboardDeviceList v-else :devices="devicesStore.devices"/>
      </div>
    </div>

  </div>
</template>

<script setup>
import { ref, computed, onMounted, onUnmounted } from 'vue'
import { useStatsStore } from '../stores/stats'
import { useDevicesStore } from '../stores/devices'
import { useSmsStore } from '../stores/sms'
import { useServerEvents } from '../composables/useServerEvents'
import { STATUS_META } from '../tokens'
import KpiTile from '../components/ui/KpiTile.vue'
import SectionHead from '../components/ui/SectionHead.vue'
import PeriodSwitch from '../components/ui/PeriodSwitch.vue'
import AppIcon from '../components/ui/AppIcon.vue'
import AutoRefreshControl from '../components/ui/AutoRefreshControl.vue'
import TabStrip from '../components/ui/TabStrip.vue'
import DashboardRecentSms from '../components/dashboard/DashboardRecentSms.vue'
import DashboardDeviceList from '../components/dashboard/DashboardDeviceList.vue'

const stats = useStatsStore()
const devicesStore = useDevicesStore()
const smsStore = useSmsStore()
const { on, degraded } = useServerEvents()
let unsubscribe = []

const mobileTab = ref('sms')
const mobileTabs = [
  { id: 'sms',  label: 'Recent SMS' },
  { id: 'devs', label: 'Устройства' },
]

const periodOptions = [
  { value: '24h', label: '24h' },
  { value: '7d',  label: '7d' },
  { value: '30d', label: '30d' },
  { value: 'all', label: 'all' },
]

const statusOrder = ['pending', 'canceled', 'processing', 'sent', 'delivered', 'send_error', 'delivery_error']

const statusKpis = computed(() => {
  const o = stats.data?.outgoing || {}
  const oPrev = stats.data?.outgoing_prev || {}
  return statusOrder.map(id => {
    const cur = o[id] ?? 0
    const prev = oPrev[id] ?? 0
    let delta = null
    if (prev > 0) {
      const pct = Math.round(((cur - prev) / prev) * 100)
      delta = pct === 0 ? '0' : (pct > 0 ? `+${pct}%` : `${pct}%`)
    } else if (cur > 0) {
      delta = `+${cur}`
    }
    return {
      id,
      label: STATUS_META[id].label,
      value: cur.toLocaleString(),
      delta,
      color: STATUS_META[id].color,
      icon: STATUS_META[id].icon,
    }
  })
})

const incomingCount = computed(() => stats.data?.incoming?.count ?? 0)
const devicesOnline = computed(() => stats.data?.devices?.online ?? devicesStore.devices.filter(d => d.is_online).length)
const devicesTotal = computed(() => stats.data?.devices?.total ?? devicesStore.devices.length)
const totalQueue = computed(() => stats.data?.devices?.total_queue ?? devicesStore.devices.reduce((s, d) => s + (d.queue ?? 0), 0))
const heldBacklog = computed(() => stats.data?.devices?.held_backlog ?? 0)
const devicesWithQueue = computed(() => devicesStore.devices.filter(d => d.queue > 0).length)

const minBattery = computed(() => stats.data?.devices?.min_battery)
const minBatteryDisplay = computed(() => minBattery.value ? `${minBattery.value.battery}%` : '—')
const minBatteryDevice = computed(() => minBattery.value?.name || '')
const minBatteryColor = computed(() => {
  const b = minBattery.value?.battery
  if (b == null) return '#3A3A3A'
  if (b <= 20) return '#E84040'
  if (b <= 40) return '#F59E0B'
  return '#3ECF6A'
})

const recentSms = computed(() => smsStore.recentList)

function refreshAll() {
  stats.fetch()
  devicesStore.fetchDevices()
  smsStore.fetchRecent()
}

onMounted(() => {
  stats.fetch()
  if (!devicesStore.devices.length) devicesStore.fetchDevices()
  smsStore.fetchRecent()

  unsubscribe.push(on('sms', () => { stats.fetch(); smsStore.fetchRecent() }))
  unsubscribe.push(on('device', () => devicesStore.fetchDevices()))
})

onUnmounted(() => {
  unsubscribe.forEach(off => off())
  unsubscribe = []
})
</script>
