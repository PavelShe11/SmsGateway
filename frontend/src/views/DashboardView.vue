<template>
  <div class="az-page" style="flex:1;overflow-y:auto;overflow-x:hidden;background:var(--bg-page);color:var(--fg);display:flex;flex-direction:column;gap:20px">

    <!-- Page-level period bar -->
    <div style="display:flex;align-items:center;gap:12px;flex-wrap:wrap;padding:10px 12px;background:var(--bg-card);border:1px solid var(--border-str);border-radius:12px">
      <div style="display:flex;flex-direction:column;gap:2px;flex:1;min-width:200px">
        <span style="font-size:13px;font-weight:700;color:var(--fg)">Период для всей страницы</span>
        <span style="font-size:12px;color:var(--fg-muted)">Применяется к исходящим и входящим</span>
      </div>
      <PeriodSwitch hint-left :modelValue="stats.period" :options="periodOptions" @update:modelValue="stats.setPeriod($event)"/>
    </div>

    <DashGroup icon="arrowUpRight" :tint="JB.accent" title="Исходящие" :meta="`по статусам · ${stats.period}`">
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
    </DashGroup>

    <div class="az-grid-1-2">
      <DashGroup icon="arrowDownLeft" :tint="JB.semInfo" title="Входящие" :meta="stats.period">
        <div style="flex:1;background:var(--bg-card);border:1px solid var(--border-sub);border-radius:10px;padding:14px 16px;min-height:80px;box-sizing:border-box;display:flex;flex-direction:column;gap:6px">
          <div style="font-size:11px;font-weight:700;color:var(--fg-muted);text-transform:uppercase;letter-spacing:0.05em;display:flex;align-items:center;gap:5px">
            <AppIcon name="inbox" :size="12" color="currentColor"/> Received in {{ stats.period }}
          </div>
          <div style="font-family:'JetBrains Mono',monospace;font-size:22px;font-weight:700;color:var(--fg);line-height:1;letter-spacing:-0.02em;font-feature-settings:'tnum'">
            {{ incomingCount.toLocaleString() }}
          </div>
        </div>
      </DashGroup>
      <DashGroup icon="smartphone" :tint="JB.semSuccess" title="Устройства" meta="сводка">
        <div class="az-grid-4" style="flex:1">
          <KpiTile label="Online" :value="`${devicesOnline} / ${devicesTotal}`" icon="smartphone" :sub="`${devicesTotal - devicesOnline} offline`"/>
          <KpiTile label="Total queue" :value="totalQueue" icon="zap" :sub="`across ${devicesWithQueue} devices`"/>
          <KpiTile label="Held" :value="heldBacklog" icon="clock" sub="ждут возврата якоря"/>
          <KpiTile label="Min battery" :value="minBatteryDisplay" icon="battery" :sub="minBatteryDevice"/>
        </div>
      </DashGroup>
    </div>

    <!-- Recent SMS + Devices list (desktop) -->
    <div class="az-grid-2-1 az-dash-split-desktop" style="flex:1;min-height:0">
      <div style="display:flex;flex-direction:column;min-height:0">
        <SectionHead>
          Recent SMS
          <template #right>
            <button class="az-link-btn" :title="hotkeyTitle('Все сообщения', 'nav.sms')" @click="$router.push('/sms')">Все сообщения <span class="az-link-arrow">→</span><KeyHint id="nav.sms" style="margin-left:6px"/></button>
          </template>
        </SectionHead>
        <DashboardRecentSms :recent-sms="recentSms"/>
      </div>

      <div style="display:flex;flex-direction:column;min-height:0">
        <!-- высота как у заголовка Recent SMS: кнопка 26px + отступ 8px -->
        <SectionHead style="min-height:34px">Устройства</SectionHead>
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
import { STATUS_META, JB } from '../tokens'
import KeyHint from '../components/hotkeys/KeyHint.vue'
import { hotkeyTitle } from '../composables/hotkeys'
import KpiTile from '../components/ui/KpiTile.vue'
import DashGroup from '../components/ui/DashGroup.vue'
import SectionHead from '../components/ui/SectionHead.vue'
import PeriodSwitch from '../components/ui/PeriodSwitch.vue'
import AppIcon from '../components/ui/AppIcon.vue'
import TabStrip from '../components/ui/TabStrip.vue'
import DashboardRecentSms from '../components/dashboard/DashboardRecentSms.vue'
import DashboardDeviceList from '../components/dashboard/DashboardDeviceList.vue'

const stats = useStatsStore()
const devicesStore = useDevicesStore()
const smsStore = useSmsStore()
const { on } = useServerEvents()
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
const recentSms = computed(() => smsStore.recentList)

onMounted(() => {
  stats.fetch()
  if (!devicesStore.devices.length) devicesStore.fetchDevices()
  smsStore.fetchRecent()

  unsubscribe.push(on('sms', () => { stats.fetch(); smsStore.fetchRecent() }))
})

onUnmounted(() => {
  unsubscribe.forEach(off => off())
  unsubscribe = []
})
</script>
