<template>
  <div style="flex:1;overflow:auto;background:#0F172A;color:#DCDCDC;padding:16px;display:flex;flex-direction:column;gap:16px">

    <!-- Title row + period -->
    <div style="display:flex;align-items:center;justify-content:space-between">
      <div>
        <div style="font-size:11px;font-weight:600;color:#8A9199;text-transform:uppercase;letter-spacing:0.06em">// dashboard</div>
        <div style="font-size:16px;font-weight:600;color:#DCDCDC;margin-top:2px">Overview</div>
      </div>
      <div style="display:flex;align-items:center;gap:8px">
        <AutoRefreshControl storageKey="dashboard" @refresh="refreshAll()"/>
        <PeriodSwitch :modelValue="stats.period" :options="periodOptions" @update:modelValue="stats.setPeriod($event)"/>
      </div>
    </div>

    <!-- KPI grid: 7 statuses -->
    <div>
      <SectionHead>Outgoing — by status</SectionHead>
      <div style="display:grid;grid-template-columns:repeat(7,1fr);gap:8px">
        <KpiTile
          v-for="s in statusKpis"
          :key="s.id"
          :label="s.label"
          :value="s.value"
          :gutter="s.color"
          :icon="s.icon"
        />
      </div>
    </div>

    <!-- Incoming + Devices summary -->
    <div style="display:grid;grid-template-columns:1fr 2fr;gap:16px">
      <div>
        <SectionHead>Incoming</SectionHead>
        <div style="background:#1E293B;border:1px solid #2B313A;border-radius:4px;padding:14px 16px;display:flex;flex-direction:column;gap:8px">
          <div style="display:flex;align-items:center;gap:8px;color:#8A9199;font-size:11px;text-transform:uppercase;font-weight:600;letter-spacing:0.06em">
            <AppIcon name="inbox" :size="12" color="currentColor"/> Received in {{ stats.period }}
          </div>
          <div style="font-family:'JetBrains Mono',monospace;font-size:28px;color:#DCDCDC;line-height:1;font-feature-settings:'tnum'">
            {{ incomingCount.toLocaleString() }}
          </div>
        </div>
      </div>
      <div>
        <SectionHead>Devices</SectionHead>
        <div style="display:grid;grid-template-columns:repeat(3,1fr);gap:8px">
          <KpiTile
            label="Online"
            :value="`${devicesOnline} / ${devicesTotal}`"
            gutter="#6A8759"
            icon="smartphone"
            :sub="`${devicesTotal - devicesOnline} offline`"
          />
          <KpiTile
            label="Total queue"
            :value="totalQueue"
            gutter="#CC7832"
            icon="zap"
            :sub="`across ${devicesWithQueue} devices`"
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

    <!-- Recent SMS + Devices list -->
    <div style="display:grid;grid-template-columns:2fr 1fr;gap:16px;flex:1;min-height:0">
      <div style="display:flex;flex-direction:column;min-height:0">
        <SectionHead>
          Recent SMS
          <template #right>
            <button @click="$router.push('/sms')" style="background:transparent;border:none;color:#87C3FF;font-size:11px;font-family:inherit;font-weight:500;cursor:pointer">Open SMS →</button>
          </template>
        </SectionHead>
        <div style="flex:1;background:#1B1F24;border:1px solid #2B313A;border-radius:4px;overflow:auto">
          <table v-if="recentSms.length" style="width:100%;border-collapse:collapse;font-family:inherit;font-size:12px">
            <thead>
              <tr style="background:#161A1F">
                <th style="width:6px"/>
                <th style="text-align:left;padding:6px 12px;font-size:10px;font-weight:600;color:#8A9199;text-transform:uppercase;letter-spacing:0.06em;border-bottom:1px solid #2B313A">TIME</th>
                <th style="text-align:left;padding:6px 12px;font-size:10px;font-weight:600;color:#8A9199;text-transform:uppercase;letter-spacing:0.06em;border-bottom:1px solid #2B313A">DIR</th>
                <th style="text-align:left;padding:6px 12px;font-size:10px;font-weight:600;color:#8A9199;text-transform:uppercase;letter-spacing:0.06em;border-bottom:1px solid #2B313A">STATUS</th>
                <th style="text-align:left;padding:6px 12px;font-size:10px;font-weight:600;color:#8A9199;text-transform:uppercase;letter-spacing:0.06em;border-bottom:1px solid #2B313A">PHONE</th>
                <th style="text-align:left;padding:6px 12px;font-size:10px;font-weight:600;color:#8A9199;text-transform:uppercase;letter-spacing:0.06em;border-bottom:1px solid #2B313A">TEXT</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="r in recentSms" :key="r.id"
                @mouseenter="hoveredRow = r.id" @mouseleave="hoveredRow = null"
                @click="$router.push('/sms')"
                :style="{ background: hoveredRow === r.id ? '#2A2F36' : 'transparent', cursor: 'pointer' }">
                <td :style="{ padding: 0, width: '6px', background: STATUS_META[r.status]?.color || '#5C6370' }"/>
                <td style="padding:6px 12px;font-family:'JetBrains Mono',monospace;font-size:11px;color:#8A9199;white-space:nowrap;border-bottom:1px solid #2B313A">{{ formatTime(r.created_at) }}</td>
                <td style="padding:6px 12px;border-bottom:1px solid #2B313A">
                  <AppIcon :name="r.direction === 'incoming' ? 'arrowDownLeft' : 'arrowUpRight'" :size="13"
                    :color="r.direction === 'incoming' ? '#6897BB' : '#8A9199'"/>
                </td>
                <td style="padding:6px 12px;border-bottom:1px solid #2B313A">
                  <span v-if="STATUS_META[r.status]" :style="{ display: 'inline-flex', alignItems: 'center', gap: '5px', color: STATUS_META[r.status].color, fontSize: '11px', fontWeight: 600 }">
                    <AppIcon :name="STATUS_META[r.status].icon" :size="12" color="currentColor"/>
                    {{ STATUS_META[r.status].label }}
                  </span>
                </td>
                <td style="padding:6px 12px;font-family:'JetBrains Mono',monospace;font-size:12px;color:#DCDCDC;white-space:nowrap;border-bottom:1px solid #2B313A">{{ r.phone_number }}</td>
                <td style="padding:6px 12px;color:#8A9199;max-width:240px;overflow:hidden;text-overflow:ellipsis;white-space:nowrap;border-bottom:1px solid #2B313A">{{ r.message }}</td>
              </tr>
            </tbody>
          </table>
          <EmptyState v-else text="// no recent messages" hint="Send your first SMS from the SMS tab."/>
        </div>
      </div>

      <div style="display:flex;flex-direction:column;min-height:0">
        <SectionHead>Bound devices</SectionHead>
        <div style="flex:1;background:#1B1F24;border:1px solid #2B313A;border-radius:4px;overflow:auto">
          <div v-if="devicesStore.devices.length" v-for="d in devicesStore.devices" :key="d.device_id"
            @click="$router.push(`/devices/${d.device_id}`)"
            @mouseenter="hoveredDev = d.device_id" @mouseleave="hoveredDev = null"
            :style="{
              position: 'relative', padding: '8px 12px 8px 14px',
              borderBottom: '1px solid #2B313A',
              background: hoveredDev === d.device_id ? '#2A2F36' : 'transparent',
              cursor: 'pointer', display: 'flex', alignItems: 'center', gap: '10px'
            }">
            <span :style="{
              position:'absolute',left:0,top:0,bottom:0,width:'3px',
              background: d.is_online ? '#6A8759' : '#5C6370'
            }"/>
            <div style="flex:1;min-width:0">
              <div style="font-size:12px;color:#DCDCDC;font-weight:500;overflow:hidden;text-overflow:ellipsis;white-space:nowrap">{{ d.name }}</div>
              <div style="font-size:10px;color:#8A9199;font-family:'JetBrains Mono',monospace;margin-top:2px">
                {{ d.is_online ? 'online' : 'offline' }}
                <span v-if="d.queue > 0" style="color:#CC7832"> · {{ d.queue }} queued</span>
              </div>
            </div>
            <span :style="{
              fontFamily: '\'JetBrains Mono\', monospace', fontSize:'11px',
              color: batteryColor(d.battery),
              display: 'inline-flex', alignItems: 'center', gap: '3px'
            }">
              <AppIcon :name="d.is_charging ? 'zap' : 'battery'" :size="11" color="currentColor"/>{{ d.battery }}%
            </span>
          </div>
          <EmptyState v-if="!devicesStore.devices.length" text="// no devices bound" hint="Connect a device from the Devices tab."/>
        </div>
      </div>
    </div>

  </div>
</template>

<script setup>
import { ref, computed, onMounted } from 'vue'
import { useStatsStore } from '../stores/stats'
import { useDevicesStore } from '../stores/devices'
import { useSmsStore } from '../stores/sms'
import { STATUS_META } from '../tokens'
import KpiTile from '../components/ui/KpiTile.vue'
import SectionHead from '../components/ui/SectionHead.vue'
import PeriodSwitch from '../components/ui/PeriodSwitch.vue'
import EmptyState from '../components/ui/EmptyState.vue'
import AppIcon from '../components/ui/AppIcon.vue'
import AutoRefreshControl from '../components/ui/AutoRefreshControl.vue'

const stats = useStatsStore()
const devicesStore = useDevicesStore()
const smsStore = useSmsStore()

const hoveredRow = ref(null)
const hoveredDev = ref(null)

const periodOptions = [
  { value: '24h', label: '24h' },
  { value: '7d',  label: '7d' },
  { value: '30d', label: '30d' },
  { value: 'all', label: 'all' },
]

const statusOrder = ['pending', 'canceled', 'processing', 'sent', 'delivered', 'send_error', 'delivery_error']

const statusKpis = computed(() => {
  const o = stats.data?.outgoing || {}
  return statusOrder.map(id => ({
    id,
    label: STATUS_META[id].label,
    value: (o[id] ?? 0).toLocaleString(),
    color: STATUS_META[id].color,
    icon: STATUS_META[id].icon,
  }))
})

const incomingCount = computed(() => stats.data?.incoming?.count ?? 0)
const devicesOnline = computed(() => stats.data?.devices?.online ?? devicesStore.devices.filter(d => d.is_online).length)
const devicesTotal = computed(() => stats.data?.devices?.total ?? devicesStore.devices.length)
const totalQueue = computed(() => stats.data?.devices?.total_queue ?? devicesStore.devices.reduce((s, d) => s + (d.queue ?? 0), 0))
const devicesWithQueue = computed(() => devicesStore.devices.filter(d => d.queue > 0).length)

const minBattery = computed(() => stats.data?.devices?.min_battery)
const minBatteryDisplay = computed(() => minBattery.value ? `${minBattery.value.battery}%` : '—')
const minBatteryDevice = computed(() => minBattery.value?.name || '')
const minBatteryColor = computed(() => {
  const b = minBattery.value?.battery
  if (b == null) return '#5C6370'
  if (b <= 20) return '#FF6B68'
  if (b <= 40) return '#CC7832'
  return '#6A8759'
})

const recentSms = computed(() => smsStore.smsList.slice(0, 7))

function formatTime(ts) {
  if (!ts) return '—'
  const d = new Date(typeof ts === 'number' ? ts * 1000 : ts)
  return d.toLocaleTimeString('ru-RU', { hour: '2-digit', minute: '2-digit', second: '2-digit' })
}

function batteryColor(b) {
  if (b == null) return '#8A9199'
  if (b <= 20) return '#FF6B68'
  if (b <= 50) return '#CC7832'
  return '#6A8759'
}

function refreshAll() {
  stats.fetch()
  devicesStore.fetchDevices()
  smsStore.fetchSms()
}

onMounted(() => {
  stats.fetch()
  if (!devicesStore.devices.length) devicesStore.fetchDevices()
  if (!smsStore.smsList.length) smsStore.fetchSms()
})
</script>
