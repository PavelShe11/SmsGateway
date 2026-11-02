<template>
  <div style="flex:1;min-height:0;position:relative;overflow:hidden;display:flex;flex-direction:column">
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
          :delta-muted="s.deltaMuted"
          :icon="s.icon"
          :loading="stats.outgoingSkeleton"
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
            <span v-if="stats.incomingSkeleton" class="az-skel" style="width:56px;height:20px"/>
            <template v-else>{{ incomingCount.toLocaleString() }}</template>
          </div>
        </div>
      </DashGroup>
      <DashGroup class="dashboard-device-summary" icon="smartphone" :tint="JB.semSuccess" title="Устройства" meta="сводка">
        <!-- Held — при стратегии hold или пока есть SMS, застрявшие с прошлого hold -->
        <TransitionGroup tag="div" name="az-tile" move-class="az-tile-move" :class="['dashboard-device-tiles', showHeld ? 'az-grid-4' : 'az-grid-3']" style="flex:1;position:relative" @before-leave="pinTile">
          <KpiTile key="online" label="Online" :value="`${devicesOnline} / ${devicesTotal}`" icon="smartphone" :sub="`${devicesTotal - devicesOnline} offline`"/>
          <KpiTile key="queue" label="Total queue" :value="totalQueue" icon="zap" :sub="`across ${devicesWithQueue} devices`"/>
          <KpiTile v-if="showHeld" key="held" label="Held" :value="heldBacklog" icon="clock" sub="ждут возврата якоря"/>
          <KpiTile key="battery" label="Min battery" :value="minBatteryDisplay" icon="battery" :sub="minBatteryDevice"/>
        </TransitionGroup>
      </DashGroup>
    </div>

    <!-- Recent SMS + Devices list (desktop) -->
    <div class="az-grid-2-1 az-dash-split-desktop" style="flex:1;min-height:0;grid-template-columns:minmax(0,2fr) minmax(0,1fr)">
      <div style="display:flex;flex-direction:column;min-width:0;min-height:0">
        <SectionHead>
          Recent SMS
          <template #right>
            <button class="az-link-btn" :title="hotkeyTitle('Все сообщения', 'nav.sms')" @click="$router.push('/sms')">Все сообщения <span class="az-link-arrow">→</span><KeyHint id="nav.sms" style="margin-left:6px"/></button>
          </template>
        </SectionHead>
        <DashboardRecentSms :recent-sms="recentSms" :devices="devicesStore.devices" @open="openSms"/>
      </div>

      <div style="display:flex;flex-direction:column;min-width:0;min-height:0">
        <!-- высота как у заголовка Recent SMS: кнопка 26px + отступ 8px -->
        <SectionHead style="min-height:34px">Устройства</SectionHead>
        <DashboardDeviceList :devices="deviceList" @fit="onDevicesFit"/>
      </div>
    </div>

    <!-- Recent SMS + Devices list (mobile) -->
    <div class="az-dash-split-mobile">
      <TabStrip v-model="mobileTab" :tabs="mobileTabs"/>
      <div style="display:flex;flex-direction:column;min-height:320px;margin-top:8px;flex:1">
        <DashboardRecentSms v-if="mobileTab === 'sms'" :recent-sms="recentSms" :devices="devicesStore.devices" @open="openSms"/>
        <DashboardDeviceList v-else :devices="deviceList" @fit="onDevicesFit"/>
      </div>
    </div>

  </div>
  <SmsDetailDrawer :detail="smsDetail" @close="closeSms" @cancel="cancelSms" @remove="removeSms" @copy="copySms"/>
  </div>
</template>

<script setup>
import { ref, computed } from 'vue'
import { useDevicesStore } from '../stores/devices'
import { useStatsStore } from '../stores/stats'
import { useSmsStore } from '../stores/sms'
import { useScreenData } from '../composables/useScreenData'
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
import SmsDetailDrawer from '../components/dashboard/SmsDetailDrawer.vue'
import { getSmsById } from '../api/sms'
import { useEscLayer } from '../composables/hotkeys'
import { emitToast } from '../composables/useToast'

const devicesStore = useDevicesStore()
const stats = useStatsStore()
const smsStore = useSmsStore()
const smsDetail = ref(null)
let detailRequest = 0
async function openSms(message) {
  const request = ++detailRequest
  smsDetail.value = message
  try {
    const full = await getSmsById(message.id)
    if (request === detailRequest) smsDetail.value = full
  } catch {
    if (request === detailRequest) emitToast({ text: 'Не удалось обновить SMS', kind: 'error' })
  }
}
function closeSms() { detailRequest++; smsDetail.value = null }
useEscLayer(() => !!smsDetail.value, closeSms)
async function cancelSms(message) {
  try { await smsStore.cancel(message.id); emitToast({ text: 'Message canceled' }) }
  catch { emitToast({ text: 'Failed to cancel', kind: 'error' }) }
}
async function removeSms(message) {
  try { await smsStore.remove(message.id); await smsStore.fetchRecent(); emitToast({ text: 'Message deleted' }) }
  catch { emitToast({ text: 'Failed to delete', kind: 'error' }) }
}
function copySms(message) {
  navigator.clipboard?.writeText(message.message || '')
  emitToast({ text: 'Text copied to clipboard' })
}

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

// Из терминального статуса не уходят: «сколько сейчас» копилось бы всё время, поэтому плитка
// показывает, сколько вошло за период, а +N совпал бы с цифрой — его нет.
const TERMINAL = new Set(['canceled', 'delivered', 'send_error', 'delivery_error'])

const statusKpis = computed(() => {
  const o = stats.outgoing?.outgoing || {}
  const passed = stats.outgoing?.outgoing_passed || {}
  return statusOrder.map(id => ({
    id,
    label: STATUS_META[id].label,
    value: (o[id] ?? 0).toLocaleString(),
    delta: TERMINAL.has(id) ? null : `+${(passed[id] ?? 0).toLocaleString()}`,
    deltaMuted: !passed[id],
    icon: STATUS_META[id].icon,
  }))
})

const incomingCount = computed(() => stats.incoming?.incoming ?? 0)
const deviceSummary = computed(() => stats.summary || {})
const deviceList = computed(() => stats.devices?.list || [])
const devicesOnline = computed(() => deviceSummary.value.online ?? 0)
const devicesTotal = computed(() => deviceSummary.value.total ?? 0)
const totalQueue = computed(() => deviceSummary.value.total_queue ?? 0)
const heldBacklog = computed(() => deviceSummary.value.held_backlog ?? 0)
const showHeld = computed(() => deviceSummary.value.unbind_strategy === 'hold' || heldBacklog.value > 0)
// Уходящая плитка выводится из сетки и гаснет на прежнем месте, соседи сдвигаются (move).
function pinTile(el) {
  Object.assign(el.style, { position: 'absolute', left: el.offsetLeft + 'px', top: el.offsetTop + 'px', width: el.offsetWidth + 'px' })
}
const devicesWithQueue = computed(() => deviceList.value.filter(d => d.queue > 0).length)

const minBattery = computed(() => deviceSummary.value.min_battery)
const minBatteryDisplay = computed(() => minBattery.value ? `${minBattery.value.battery}%` : '—')
const minBatteryDevice = computed(() => minBattery.value?.name || '')
const recentSms = computed(() => smsStore.recentList)

// Части грузятся и обновляются независимо: исходящие, входящие и последние SMS — по sms
// (и смене периода в setPeriod), устройства — по device и sms (очередь телефона меняют SMS).
useScreenData({
  key: 'dashboard',
  kinds: ['sms'],
  hasData: () => stats.outgoing != null,
  load: () => Promise.all([stats.fetchOutgoing(), stats.fetchIncoming(), smsStore.fetchRecent()]),
})
useScreenData({
  key: 'dashboard:devices',
  kinds: ['device', 'sms'],
  hasData: () => stats.devices != null,
  load: () => stats.fetchDevices(),
})

useScreenData({
  key: 'devices:all',
  kinds: ['device', 'sms'],
  hasData: () => devicesStore.devices.length > 0,
  load: async () => { await devicesStore.fetchDevices(); return !devicesStore.error },
})

// Список устройств сообщает, сколько строк влезает: запрашиваем ровно столько.
function onDevicesFit(n) {
  if (n === stats.devicesLimit) return
  stats.devicesLimit = n
  stats.fetchDevices()
}
</script>
