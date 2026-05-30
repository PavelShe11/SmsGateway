<template>
  <div style="flex:1;display:flex;flex-direction:column;background:#0F172A;color:#DCDCDC;min-height:0;position:relative">

    <!-- Send form -->
    <div style="padding:12px;background:#0F172A;border-bottom:1px solid #2B313A;display:flex;flex-direction:column;gap:8px">
      <SectionHead>// send message</SectionHead>
      <div style="display:grid;grid-template-columns:240px 1fr 200px 140px auto;gap:8px;align-items:flex-start">
        <BaseInput v-model="phoneNumber" placeholder="+7 921 555 0142" icon="smartphone" mono full/>
        <div>
          <textarea
            v-model="messageText"
            maxlength="300"
            placeholder="Message text..."
            :style="textareaStyle"
          />
          <div :style="{
            fontSize:'10px', fontFamily:'\'JetBrains Mono\',monospace', marginTop:'2px',
            color: overLimit ? '#FF6B68' : (messageText.length > 240 ? '#CC7832' : '#8A9199'),
            display:'flex', alignItems:'center', justifyContent:'space-between'
          }">
            <span>max 300 chars</span>
            <span>{{ messageText.length }}/300</span>
          </div>
        </div>
        <BaseSelect v-model="selectedDevice" :options="deviceOptions" :placeholder="noDevices ? 'No online devices' : 'Auto'" full :disabled="noDevices"/>
        <BaseSelect v-model="selectedSim" :options="simOptions" full/>
        <BaseButton variant="primary" icon="send" :disabled="!canSend" @click="handleSend">
          Send
        </BaseButton>
      </div>
      <div v-if="noDevices" style="font-size:11px;color:#CC7832;font-family:'JetBrains Mono',monospace;display:flex;align-items:center;gap:5px">
        <AppIcon name="alertTriangle" :size="11" color="currentColor"/>
        No online active devices — connect a device to send.
      </div>
    </div>

    <!-- Tabs -->
    <TabStrip v-model="statusTab" :tabs="statusTabs"/>

    <!-- Filter row -->
    <div style="display:flex;align-items:center;gap:8px;padding:8px 16px;border-bottom:1px solid #2B313A;background:#0F172A">
      <BaseInput v-model="searchQuery" icon="search" placeholder="Search phone or text..." :style="{ width: '240px' }"/>
      <BaseSelect v-model="dirFilter" :options="dirOptions"/>
      <BaseSelect v-model="deviceFilter" :options="deviceFilterOptions"/>
      <span style="flex:1"/>
      <AutoRefreshControl storageKey="sms" @refresh="sms.fetchSms()"/>
      <BaseButton variant="secondary" icon="refresh" @click="sms.fetchSms()">Refresh</BaseButton>
    </div>

    <!-- Table -->
    <div ref="tableContainer" style="flex:1;overflow:auto;background:#1B1F24">
      <EmptyState v-if="!sms.smsList.length"
        text="// no messages match these filters"
        hint="Try clearing the search or status filter."/>
      <table v-else style="width:100%;border-collapse:collapse;font-family:inherit;font-size:12px">
        <thead>
          <tr style="background:#161A1F;position:sticky;top:0;z-index:1">
            <th style="width:6px"/>
            <th :style="thStyle">TIME</th>
            <th :style="thStyle">DIR</th>
            <th :style="thStyle">STATUS</th>
            <th :style="thStyle">PHONE</th>
            <th :style="thStyle">TEXT</th>
            <th :style="thStyle">DEVICE</th>
            <th :style="thStyle">SIM</th>
            <th :style="{ ...thStyle, width: '60px' }"/>
          </tr>
        </thead>
        <tbody>
          <tr v-if="sms.loading && !sms.smsList.length">
            <td colspan="9" style="padding:24px;text-align:center;color:#8A9199;font-family:'JetBrains Mono',monospace">// loading...</td>
          </tr>
          <tr v-for="r in sms.smsList" :key="r.id"
            @click="detail = r"
            @mouseenter="hovered = r.id" @mouseleave="hovered = null"
            :style="{ background: hovered === r.id ? '#2A2F36' : 'transparent', cursor: 'pointer' }">
            <td :style="{ padding: 0, width: '6px', background: STATUS_META[r.status]?.color || '#5C6370' }"/>
            <td :style="{ ...tdStyle, fontFamily: '\'JetBrains Mono\', monospace', fontSize: '11px', color: '#8A9199', whiteSpace: 'nowrap' }">{{ formatTime(r.created_at) }}</td>
            <td :style="tdStyle">
              <AppIcon :name="r.direction === 'incoming' ? 'arrowDownLeft' : 'arrowUpRight'" :size="13"
                :color="r.direction === 'incoming' ? '#6897BB' : '#8A9199'"/>
            </td>
            <td :style="tdStyle">
              <span v-if="STATUS_META[r.status]" :style="{ display:'inline-flex', alignItems:'center', gap:'5px', color: STATUS_META[r.status].color, fontSize:'11px', fontWeight:600 }">
                <AppIcon :name="STATUS_META[r.status].icon" :size="12" color="currentColor"/>
                {{ STATUS_META[r.status].label }}
              </span>
            </td>
            <td :style="{ ...tdStyle, fontFamily: '\'JetBrains Mono\', monospace', fontSize: '12px', color: '#DCDCDC', whiteSpace: 'nowrap' }">{{ r.phone_number }}</td>
            <td :style="{ ...tdStyle, color: '#8A9199', maxWidth: '360px', overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap' }">{{ r.message }}</td>
            <td :style="{ ...tdStyle, fontSize: '11px', color: '#8A9199', whiteSpace: 'nowrap' }">{{ deviceName(r) }}</td>
            <td :style="{ ...tdStyle, fontFamily: '\'JetBrains Mono\', monospace', fontSize: '11px', color: '#8A9199' }">{{ simSlot(r) }}</td>
            <td :style="tdStyle">
              <div :style="{ display: 'flex', gap: '2px', opacity: hovered === r.id ? 1 : 0, transition: 'opacity 80ms' }">
                <button v-if="r.status === 'pending'" @click.stop="cancel(r)" title="Cancel" :style="actionBtnStyle">
                  <AppIcon name="ban" :size="12" color="currentColor"/>
                </button>
                <button @click.stop="copyText(r)" title="Copy" :style="actionBtnStyle">
                  <AppIcon name="copy" :size="12" color="currentColor"/>
                </button>
                <button @click.stop="remove(r)" title="Delete" :style="{ ...actionBtnStyle, color: '#FF6B68' }">
                  <AppIcon name="trash" :size="12" color="currentColor"/>
                </button>
              </div>
            </td>
          </tr>
        </tbody>
      </table>
    </div>

    <!-- Pagination -->
    <div style="padding:8px 16px;display:flex;align-items:center;justify-content:space-between;border-top:1px solid #2B313A;background:#0F172A;font-family:'JetBrains Mono',monospace;font-size:11px;color:#8A9199">
      <span>{{ sms.smsList.length }} / {{ sms.pagination.total }} total</span>
      <div style="display:flex;align-items:center;gap:6px">
        <BaseButton variant="ghost" size="sm" icon="chevronLeft" :disabled="sms.pagination.page <= 1" @click="prevPage"/>
        <span style="font-family:'JetBrains Mono',monospace;font-size:11px;color:#DCDCDC;padding:0 6px">page {{ sms.pagination.page }}</span>
        <BaseButton variant="ghost" size="sm" iconRight="chevronRight" :disabled="sms.smsList.length < sms.pagination.page_size" @click="nextPage"/>
      </div>
    </div>

    <!-- Detail drawer -->
    <Transition name="sms-drawer">
      <div v-if="detail" @click="detail = null" style="position:absolute;inset:0;background:rgba(0,0,0,0.4);z-index:60;display:flex;justify-content:flex-end" class="sms-drawer-overlay">
        <div @click.stop :style="drawerStyle" class="sms-drawer-panel">
        <div style="padding:10px 14px;border-bottom:1px solid #2B313A;display:flex;align-items:center;justify-content:space-between">
          <div style="font-family:'JetBrains Mono',monospace;font-size:12px;color:#8A9199">SMS #{{ detail.id }}</div>
          <button @click="detail = null" style="background:transparent;border:none;color:#8A9199;cursor:pointer;padding:4px;display:inline-flex">
            <AppIcon name="x" :size="14" color="currentColor"/>
          </button>
        </div>
        <div style="padding:14px;flex:1;overflow:auto;display:flex;flex-direction:column;gap:14px">
          <div :style="{ display:'inline-flex', alignItems:'center', gap:'6px', color: STATUS_META[detail.status]?.color, fontSize:'13px', fontWeight:600 }">
            <AppIcon :name="STATUS_META[detail.status]?.icon" :size="14" color="currentColor"/>
            {{ STATUS_META[detail.status]?.label }}
          </div>
          <div>
            <div style="font-size:10px;color:#8A9199;text-transform:uppercase;letter-spacing:0.06em;font-weight:600">Phone</div>
            <div style="font-family:'JetBrains Mono',monospace;color:#DCDCDC;font-size:13px;margin-top:2px">{{ detail.phone_number }}</div>
          </div>
          <div>
            <div style="font-size:10px;color:#8A9199;text-transform:uppercase;letter-spacing:0.06em;font-weight:600">Text</div>
            <div style="font-size:13px;color:#DCDCDC;margin-top:4px;padding:8px;background:#1B1F24;border:1px solid #2B313A;border-radius:4px;line-height:1.5;white-space:pre-wrap">{{ detail.message }}</div>
          </div>
          <div style="display:grid;grid-template-columns:1fr 1fr;gap:10px">
            <div>
              <div style="font-size:10px;color:#8A9199;text-transform:uppercase;letter-spacing:0.06em;font-weight:600">Device</div>
              <div style="font-size:12px;color:#DCDCDC;margin-top:2px">{{ deviceName(detail) || '—' }}</div>
            </div>
            <div>
              <div style="font-size:10px;color:#8A9199;text-transform:uppercase;letter-spacing:0.06em;font-weight:600">SIM</div>
              <div style="font-family:'JetBrains Mono',monospace;font-size:12px;color:#DCDCDC;margin-top:2px">{{ simSlot(detail) }}</div>
            </div>
          </div>
          <div v-if="detail.error" style="padding:8px;background:rgba(255,107,104,0.08);border:1px solid #FF6B6855;border-radius:4px">
            <div style="font-size:10px;color:#FF6B68;text-transform:uppercase;letter-spacing:0.06em;font-weight:600">Error</div>
            <div style="font-size:12px;color:#DCDCDC;margin-top:2px;font-family:'JetBrains Mono',monospace">{{ detail.error }}</div>
          </div>
        </div>
        <div style="padding:10px;border-top:1px solid #2B313A;display:flex;gap:6px;justify-content:flex-end">
          <BaseButton v-if="detail.status === 'pending'" variant="destructive" icon="ban" @click="cancel(detail); detail = null">Cancel</BaseButton>
          <BaseButton variant="secondary" icon="copy" @click="copyText(detail)">Copy</BaseButton>
          <BaseButton variant="destructive" icon="trash" @click="remove(detail); detail = null">Delete</BaseButton>
        </div>
        </div>
      </div>
    </Transition>
  </div>
</template>

<style scoped>
.sms-drawer-enter-active,
.sms-drawer-leave-active {
  transition: opacity 180ms ease;
}
.sms-drawer-enter-active .sms-drawer-panel,
.sms-drawer-leave-active .sms-drawer-panel {
  transition: transform 200ms cubic-bezier(0.2, 0.7, 0.3, 1);
}
.sms-drawer-enter-from,
.sms-drawer-leave-to {
  opacity: 0;
}
.sms-drawer-enter-from .sms-drawer-panel,
.sms-drawer-leave-to .sms-drawer-panel {
  transform: translateX(100%);
}
</style>

<script setup>
import { ref, computed, watch, onMounted, onUnmounted, nextTick } from 'vue'
import { useSmsStore } from '../stores/sms'
import { useDevicesStore } from '../stores/devices'
import { STATUS_META } from '../tokens'
import BaseButton from '../components/ui/BaseButton.vue'
import BaseInput from '../components/ui/BaseInput.vue'
import BaseSelect from '../components/ui/BaseSelect.vue'
import TabStrip from '../components/ui/TabStrip.vue'
import SectionHead from '../components/ui/SectionHead.vue'
import EmptyState from '../components/ui/EmptyState.vue'
import AppIcon from '../components/ui/AppIcon.vue'
import AutoRefreshControl from '../components/ui/AutoRefreshControl.vue'
import { emitToast } from '../composables/useToast'

const sms = useSmsStore()
const devicesStore = useDevicesStore()

const tableContainer = ref(null)
function recalcPageSize() {
  if (!tableContainer.value) return
  const containerH = tableContainer.value.getBoundingClientRect().height
  const headEl = tableContainer.value.querySelector('thead tr')
  const rowEl = tableContainer.value.querySelector('tbody tr')
  const headH = headEl ? headEl.getBoundingClientRect().height : 30
  const rowH = rowEl ? rowEl.getBoundingClientRect().height : 40
  const rows = Math.floor((containerH - headH) / rowH) + 1
  const size = Math.max(5, rows)
  if (size !== sms.pagination.page_size) {
    sms.pagination.page_size = size
    sms.pagination.page = 1
    sms.fetchSms()
  }
}

watch(() => sms.smsList.length, async (len) => {
  if (len === 0 || !tableContainer.value) return
  await nextTick()
  const containerH = tableContainer.value.getBoundingClientRect().height
  const headEl = tableContainer.value.querySelector('thead tr')
  const rowEl = tableContainer.value.querySelector('tbody tr')
  const headH = headEl ? headEl.getBoundingClientRect().height : 30
  const rowH = rowEl ? rowEl.getBoundingClientRect().height : 40
  const size = Math.max(5, Math.floor((containerH - headH) / rowH) + 1)
  sms.pagination.page_size = size
  sms.pagination.page = 1
  sms.fetchSms()
}, { once: true })

let ro = null

const phoneNumber = ref('')
const messageText = ref('')
const selectedDevice = ref('')
const selectedSim = ref('-2')
const searchQuery = ref('')
const statusTab = ref('all')
const dirFilter = ref('all')
const deviceFilter = ref('')
const hovered = ref(null)
const detail = ref(null)

const overLimit = computed(() => messageText.value.length > 300)
const onlineDevices = computed(() => devicesStore.devices.filter(d => d.is_online && d.is_active))
const noDevices = computed(() => onlineDevices.value.length === 0)
const canSend = computed(() => phoneNumber.value && messageText.value && !overLimit.value && !noDevices.value)

const deviceOptions = computed(() => [
  { value: '', label: 'Auto' },
  ...onlineDevices.value.map(d => ({
    value: d.device_id,
    label: d.name + (d.queue > 0 ? ` (${d.queue})` : ''),
  })),
])

const simOptions = computed(() => {
  const dev = devicesStore.devices.find(d => d.device_id === selectedDevice.value)
  if (!dev || !dev.sim_list?.length) return [{ value: '-2', label: 'Device default' }]
  return [
    { value: '-2', label: 'Device default' },
    { value: '-1', label: 'Any SIM' },
    ...dev.sim_list.filter(s => s.id).map(s => ({ value: s.id, label: `Slot ${s.slot} · ${s.operator || ''}` })),
  ]
})

const dirOptions = [
  { value: 'all', label: 'All directions' },
  { value: 'outgoing', label: 'Outgoing' },
  { value: 'incoming', label: 'Incoming' },
]

const deviceFilterOptions = computed(() => [
  { value: '', label: 'All devices' },
  ...devicesStore.devices.map(d => ({ value: d.device_id, label: d.name })),
])

const statusTabs = computed(() => {
  const list = sms.smsList
  return [
    { id: 'all',         label: 'All',         count: sms.pagination.total },
    { id: 'pending',     label: 'Pending',     count: list.filter(r => r.status === 'pending').length },
    { id: 'processing',  label: 'Processing',  count: list.filter(r => r.status === 'processing').length },
    { id: 'sent',        label: 'Sent',        count: list.filter(r => r.status === 'sent').length },
    { id: 'delivered',   label: 'Delivered',   count: list.filter(r => r.status === 'delivered').length },
    { id: 'errors',      label: 'Errors',      count: list.filter(r => r.status === 'send_error' || r.status === 'delivery_error').length },
  ]
})

const thStyle = {
  textAlign: 'left',
  padding: '6px 12px',
  height: '26px',
  fontSize: '10px',
  fontWeight: 600,
  color: '#8A9199',
  textTransform: 'uppercase',
  letterSpacing: '0.06em',
  borderBottom: '1px solid #2B313A',
  whiteSpace: 'nowrap',
}

const tdStyle = {
  padding: '6px 12px',
  borderBottom: '1px solid #2B313A',
  color: '#DCDCDC',
  height: '28px',
}

const actionBtnStyle = {
  width: '22px',
  height: '22px',
  padding: 0,
  borderRadius: '3px',
  border: 'none',
  background: 'transparent',
  cursor: 'pointer',
  color: '#8A9199',
  display: 'inline-flex',
  alignItems: 'center',
  justifyContent: 'center',
}

const textareaStyle = computed(() => ({
  width: '100%',
  minHeight: '28px',
  height: '28px',
  padding: '6px 8px',
  borderRadius: '4px',
  background: '#1B1F24',
  border: `1px solid ${overLimit.value ? '#FF6B68' : '#3C4250'}`,
  color: '#DCDCDC',
  fontFamily: 'inherit',
  fontSize: '13px',
  resize: 'vertical',
  outline: 'none',
  boxSizing: 'border-box',
}))

const drawerStyle = {
  width: '420px',
  height: '100%',
  background: '#1E293B',
  borderLeft: '1px solid #3C4250',
  display: 'flex',
  flexDirection: 'column',
}

function formatTime(ts) {
  if (!ts) return '—'
  const d = new Date(typeof ts === 'number' ? ts * 1000 : ts)
  return d.toLocaleTimeString('ru-RU', { hour: '2-digit', minute: '2-digit', second: '2-digit' })
}

function deviceName(r) {
  return r.device_took_name || (() => {
    const id = r.device_took_id || r.device_id
    return devicesStore.devices.find(d => d.device_id === id)?.name || ''
  })()
}

function simSlot(r) {
  if (r.sim_took_slot != null) return `Slot ${r.sim_took_slot}`
  return '—'
}

async function handleSend() {
  const payload = { phone_number: phoneNumber.value, message: messageText.value }
  if (selectedDevice.value) payload.device_id = selectedDevice.value
  if (selectedSim.value && selectedSim.value !== '-2') payload.sim_id = selectedSim.value
  try {
    await sms.send(payload)
    phoneNumber.value = ''
    messageText.value = ''
    emitToast({ text: 'Message queued' })
  } catch {
    emitToast({ text: 'Failed to send message', kind: 'error' })
  }
}

async function cancel(r) {
  try {
    await sms.cancel(r.id)
    emitToast({ text: 'Message canceled' })
  } catch {
    emitToast({ text: 'Failed to cancel', kind: 'error' })
  }
}

async function remove(r) {
  try {
    await sms.remove(r.id)
    emitToast({ text: 'Message deleted' })
  } catch {
    emitToast({ text: 'Failed to delete', kind: 'error' })
  }
}

function copyText(r) {
  navigator.clipboard?.writeText(r.message || '')
  emitToast({ text: 'Text copied to clipboard' })
}

function prevPage() { sms.pagination.page--; sms.fetchSms() }
function nextPage() { sms.pagination.page++; sms.fetchSms() }

let searchTimer = null
watch(searchQuery, (val) => {
  clearTimeout(searchTimer)
  searchTimer = setTimeout(() => {
    sms.filters.search = val
    sms.pagination.page = 1
    sms.fetchSms()
  }, 300)
})

watch(statusTab, (val) => {
  if (val === 'all')         sms.filters.status = []
  else if (val === 'errors') sms.filters.status = ['send_error', 'delivery_error']
  else                       sms.filters.status = [val]
  sms.pagination.page = 1
  sms.fetchSms()
})

watch(dirFilter, (val) => {
  sms.filters.direction = val === 'all' ? null : val
  sms.pagination.page = 1
  sms.fetchSms()
})

watch(deviceFilter, (val) => {
  sms.filters.device = val || null
  sms.pagination.page = 1
  sms.fetchSms()
})

onMounted(() => {
  if (!devicesStore.devices.length) devicesStore.fetchDevices()
  ro = new ResizeObserver(recalcPageSize)
  ro.observe(tableContainer.value)
  recalcPageSize()
})

onUnmounted(() => {
  ro?.disconnect()
})
</script>
