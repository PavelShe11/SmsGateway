<template>
  <div style="flex:1;display:flex;flex-direction:column;background:#191919;color:#FFFFFF;min-height:0;position:relative">

    <!-- Send form -->
    <div style="padding:12px;background:#191919;border-bottom:1px solid #242424;display:flex;flex-direction:column;gap:8px;flex-shrink:0">
      <SectionHead>Отправить сообщение</SectionHead>
      <div class="az-send-grid">
        <BaseInput v-model="phoneNumber" placeholder="+7 921 555 0142" icon="smartphone" mono full/>
        <div>
          <textarea
            v-model="messageText"
            maxlength="300"
            placeholder="Текст сообщения..."
            :style="textareaStyle"
          />
          <div :style="{
            fontSize:'11px', fontFamily:'\'JetBrains Mono\',monospace', marginTop:'2px',
            color: overLimit ? '#E84040' : (messageText.length > 240 ? '#F59E0B' : '#666666'),
            display:'flex', alignItems:'center', justifyContent:'flex-end'
          }">
            <span>{{ messageText.length }}/300</span>
          </div>
        </div>
        <BaseSelect v-model="selectedDevice" :options="deviceOptions" :placeholder="noDevices ? 'Нет устройств' : 'Авто'" full :disabled="noDevices"/>
        <BaseSelect v-model="selectedSim" :options="simOptions" full/>
        <BaseButton variant="primary" icon="send" :disabled="!canSend" @click="handleSend">
          Отправить
        </BaseButton>
      </div>
      <div v-if="noDevices" style="font-size:11px;color:#F59E0B;font-family:'JetBrains Mono',monospace;display:flex;align-items:center;gap:5px">
        <AppIcon name="alertTriangle" :size="11" color="currentColor"/>
        Нет онлайн-устройств — подключите устройство, чтобы отправить.
      </div>
      <div v-else-if="hasInactiveOnly" style="font-size:11px;color:#F59E0B;font-family:'JetBrains Mono',monospace;display:flex;align-items:center;gap:5px">
        <AppIcon name="alertTriangle" :size="11" color="currentColor"/>
        Все устройства деактивированы — включите устройство в настройках.
      </div>
    </div>

    <!-- Tabs -->
    <TabStrip v-model="statusTab" :tabs="statusTabs"/>

    <!-- Filter row -->
    <div class="az-filter-row" style="display:flex;align-items:center;gap:8px;padding:8px 16px;border-bottom:1px solid #242424;background:#191919;flex-shrink:0">
      <BaseInput v-model="searchQuery" icon="search" placeholder="Поиск по номеру или тексту..." :style="{ width: '240px' }"/>
      <BaseSelect v-model="dirFilter" :options="dirOptions"/>
      <BaseSelect v-model="deviceFilter" :options="deviceFilterOptions"/>
      <span class="hide-mobile" style="flex:1"/>
      <AutoRefreshControl storageKey="sms" @refresh="sms.fetchSms()"/>
      <BaseButton variant="secondary" icon="refresh" @click="sms.fetchSms()">Обновить</BaseButton>
    </div>

    <!-- Table -->
    <div ref="tableContainer" style="flex:1;min-height:0;overflow:auto;background:#202020">
      <EmptyState v-if="!sms.smsList.length"
        text="// нет сообщений по этим фильтрам"
        hint="Попробуйте сбросить поиск или фильтр по статусу."/>
      <table v-else style="min-width:100%;border-collapse:collapse;font-family:inherit;font-size:12px">
        <thead>
          <tr style="background:#141414;position:sticky;top:0;z-index:1">
            <th :style="{ ...thStyle, width: '32px', paddingRight: 0 }">
              <BaseCheckbox
                :checked="selected.size === sms.smsList.length && sms.smsList.length > 0"
                :indeterminate="selected.size > 0 && selected.size < sms.smsList.length"
                @click="selected.size === sms.smsList.length ? clearSel() : selectAll()"
              />
            </th>
            <th :style="thStyle">ВРЕМЯ</th>
            <th :style="thStyle">НАПР.</th>
            <th :style="thStyle">СТАТУС</th>
            <th :style="thStyle">ТЕЛЕФОН</th>
            <th :style="thStyle">ТЕКСТ</th>
            <th :style="thStyle">УСТРОЙСТВО</th>
            <th :style="thStyle">SIM</th>
            <th :style="{ ...thStyle, width: '60px' }"/>
          </tr>
        </thead>
        <tbody>
          <tr v-if="sms.loading && !sms.smsList.length">
            <td colspan="9" style="padding:24px;text-align:center;color:#666666;font-family:'JetBrains Mono',monospace">// загрузка...</td>
          </tr>
          <tr v-for="r in sms.smsList" :key="r.id"
            @click="onRowClick(r)"
            @mouseenter="hovered = r.id" @mouseleave="hovered = null"
            :style="{ background: selected.has(r.id) ? 'rgba(255,100,0,0.07)' : (hovered === r.id ? '#242424' : 'transparent'), cursor: 'pointer' }">
            <td :style="{ ...tdStyle, width: '32px', paddingRight: 0 }">
              <BaseCheckbox :checked="selected.has(r.id)" @click="toggleSel(r.id)"/>
            </td>
            <td :style="{ ...tdStyle, fontFamily: '\'JetBrains Mono\', monospace', fontSize: '11px', color: '#666666', whiteSpace: 'nowrap' }">{{ formatTime(r.created_at) }}</td>
            <td :style="tdStyle">
              <AppIcon :name="r.direction === 'incoming' ? 'arrowDownLeft' : 'arrowUpRight'" :size="13"
                :color="r.direction === 'incoming' ? '#60A5FA' : '#666666'"/>
            </td>
            <td :style="tdStyle">
              <span v-if="STATUS_META[r.status]" :style="{ display:'inline-flex', alignItems:'center', gap:'5px', color: STATUS_META[r.status].color, fontSize:'11px', fontWeight:600 }">
                <AppIcon :name="STATUS_META[r.status].icon" :size="12" color="currentColor"/>
                {{ STATUS_META[r.status].label }}
              </span>
            </td>
            <td :style="{ ...tdStyle, fontFamily: '\'JetBrains Mono\', monospace', fontSize: '12px', color: '#FFFFFF', whiteSpace: 'nowrap' }">{{ r.phone_number }}</td>
            <td :style="{ ...tdStyle, color: '#666666', maxWidth: '360px', overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap' }">{{ r.message }}</td>
            <td :style="{ ...tdStyle, fontSize: '11px', color: '#666666', whiteSpace: 'nowrap' }">{{ deviceName(r) }}</td>
            <td :style="{ ...tdStyle, fontFamily: '\'JetBrains Mono\', monospace', fontSize: '11px', color: '#666666' }">{{ simSlot(r) }}</td>
            <td :style="tdStyle">
              <div :style="{ display: 'flex', gap: '2px', opacity: hovered === r.id ? 1 : 0, transition: 'opacity 80ms' }">
                <button v-if="r.status === 'pending'" @click.stop="cancel(r)" title="Отменить" :style="actionBtnStyle">
                  <AppIcon name="ban" :size="12" color="currentColor"/>
                </button>
                <button @click.stop="copyText(r)" title="Копировать" :style="actionBtnStyle">
                  <AppIcon name="copy" :size="12" color="currentColor"/>
                </button>
                <button @click.stop="remove(r)" title="Удалить" :style="{ ...actionBtnStyle, color: '#E84040' }">
                  <AppIcon name="trash" :size="12" color="currentColor"/>
                </button>
              </div>
            </td>
          </tr>
        </tbody>
      </table>
    </div>

    <!-- Pagination -->
    <Pagination
      :page="sms.pagination.page"
      :total-pages="totalPages"
      :total="sms.pagination.total"
      :page-size="sms.pagination.page_size"
      @page="goToPage"
    />

    <!-- Bulk actions -->
    <BulkBar
      :count="selected.size"
      :total="sms.smsList.length"
      :actions="bulkActions"
      @select-all="selectAll"
      @clear="clearSel"
    />

    <!-- Detail drawer -->
    <Transition name="sms-drawer">
      <div v-if="detail" @click="detail = null" style="position:absolute;inset:0;background:rgba(0,0,0,0.4);z-index:60;display:flex;justify-content:flex-end" class="sms-drawer-overlay">
        <div @click.stop :style="drawerStyle" class="sms-drawer-panel">
        <div style="padding:10px 14px;border-bottom:1px solid #242424;display:flex;align-items:center;justify-content:space-between">
          <div style="font-family:'JetBrains Mono',monospace;font-size:12px;color:#666666">SMS #{{ detail.id }}</div>
          <button @click="detail = null" style="background:transparent;border:none;color:#666666;cursor:pointer;padding:4px;display:inline-flex">
            <AppIcon name="x" :size="14" color="currentColor"/>
          </button>
        </div>
        <div style="padding:14px;flex:1;overflow:auto;display:flex;flex-direction:column;gap:14px">
          <div :style="{ display:'inline-flex', alignItems:'center', gap:'6px', color: STATUS_META[detail.status]?.color, fontSize:'13px', fontWeight:600 }">
            <AppIcon :name="STATUS_META[detail.status]?.icon" :size="14" color="currentColor"/>
            {{ STATUS_META[detail.status]?.label }}
          </div>
          <div>
            <div style="font-size:10px;color:#666666;text-transform:uppercase;letter-spacing:0.06em;font-weight:600">Телефон</div>
            <div style="font-family:'JetBrains Mono',monospace;color:#FFFFFF;font-size:13px;margin-top:2px">{{ detail.phone_number }}</div>
          </div>
          <div>
            <div style="font-size:10px;color:#666666;text-transform:uppercase;letter-spacing:0.06em;font-weight:600">Текст</div>
            <div style="font-size:13px;color:#FFFFFF;margin-top:4px;padding:8px;background:#161616;border:1px solid #242424;border-radius:4px;line-height:1.5;white-space:pre-wrap">{{ detail.message }}</div>
          </div>
          <div style="display:grid;grid-template-columns:1fr 1fr;gap:10px">
            <div>
              <div style="font-size:10px;color:#666666;text-transform:uppercase;letter-spacing:0.06em;font-weight:600">Устройство</div>
              <div style="font-size:12px;color:#FFFFFF;margin-top:2px">{{ deviceName(detail) || '—' }}</div>
            </div>
            <div>
              <div style="font-size:10px;color:#666666;text-transform:uppercase;letter-spacing:0.06em;font-weight:600">SIM</div>
              <div style="font-family:'JetBrains Mono',monospace;font-size:12px;color:#FFFFFF;margin-top:2px">{{ simSlot(detail) }}</div>
            </div>
          </div>
          <div v-if="detail.error" style="padding:8px;background:rgba(232,64,64,0.08);border:1px solid #E8404055;border-radius:4px">
            <div style="font-size:10px;color:#E84040;text-transform:uppercase;letter-spacing:0.06em;font-weight:600">Ошибка</div>
            <div style="font-size:12px;color:#FFFFFF;margin-top:2px;font-family:'JetBrains Mono',monospace">{{ detail.error }}</div>
          </div>
        </div>
        <div style="padding:10px;border-top:1px solid #242424;display:flex;gap:6px;justify-content:flex-end">
          <BaseButton v-if="detail.status === 'pending'" variant="destructive" icon="ban" @click="cancel(detail); detail = null">Отменить</BaseButton>
          <BaseButton variant="secondary" icon="copy" @click="copyText(detail)">Копировать</BaseButton>
          <BaseButton variant="destructive" icon="trash" @click="remove(detail); detail = null">Удалить</BaseButton>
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
import { ref, reactive, computed, watch, onMounted, onUnmounted, nextTick } from 'vue'
import { useSmsStore } from '../stores/sms'
import { useDevicesStore } from '../stores/devices'
import { STATUS_META } from '../tokens'
import BaseButton from '../components/ui/BaseButton.vue'
import BaseInput from '../components/ui/BaseInput.vue'
import BaseSelect from '../components/ui/BaseSelect.vue'
import BaseCheckbox from '../components/ui/BaseCheckbox.vue'
import BulkBar from '../components/ui/BulkBar.vue'
import Pagination from '../components/ui/Pagination.vue'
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
const statusTotals = reactive({ all: 0, pending: 0, processing: 0, sent: 0, delivered: 0, errors: 0 })
const dirFilter = ref('all')
const deviceFilter = ref('')
const hovered = ref(null)
const detail = ref(null)
const selected = ref(new Set())

function toggleSel(id) {
  const next = new Set(selected.value)
  if (next.has(id)) next.delete(id)
  else next.add(id)
  selected.value = next
}
function selectAll() {
  selected.value = new Set(sms.smsList.map(r => r.id))
}
function clearSel() {
  selected.value = new Set()
}
function onRowClick(r) {
  if (selected.value.size > 0) { toggleSel(r.id); return }
  detail.value = r
}

const totalPages = computed(() => {
  const t = sms.pagination.total
  const ps = sms.pagination.page_size
  return ps > 0 ? Math.max(1, Math.ceil(t / ps)) : 1
})

function goToPage(p) {
  sms.pagination.page = p
  clearSel()
  sms.fetchSms()
}

const bulkActions = computed(() => {
  const list = sms.smsList.filter(r => selected.value.has(r.id))
  const out = []
  if (list.some(r => r.status === 'pending')) {
    out.push({ label: 'Отменить', icon: 'ban', danger: true, onClick: () => bulkCancel() })
  }
  if (list.some(r => r.status === 'send_error' || r.status === 'delivery_error')) {
    out.push({ label: 'Повторить', icon: 'rotateCcw', onClick: () => bulkRetry() })
  }
  out.push({ label: 'Удалить', icon: 'trash', danger: true, onClick: () => bulkDelete() })
  return out
})

async function bulkCancel() {
  const ids = [...selected.value]
  for (const id of ids) {
    try { await sms.cancel(id) } catch {}
  }
  emitToast({ text: `Отменено ${ids.length}` })
  clearSel()
}
async function bulkRetry() {
  emitToast({ text: `Повтор ${selected.value.size}` })
  clearSel()
}
async function bulkDelete() {
  const ids = [...selected.value]
  for (const id of ids) {
    try { await sms.remove(id) } catch {}
  }
  emitToast({ text: `Удалено ${ids.length}` })
  clearSel()
}

const overLimit = computed(() => messageText.value.length > 300)
const onlineDevices = computed(() => devicesStore.devices.filter(d => d.is_online))
const noDevices = computed(() => onlineDevices.value.length === 0)
const hasInactiveOnly = computed(() => !noDevices.value && onlineDevices.value.every(d => !d.is_active))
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
  if (!dev || !dev.sim_list?.length) return [{ value: '-2', label: 'Авто' }]
  return [
    { value: '-2', label: 'Авто' },
    { value: '-1', label: 'Любая SIM' },
    ...dev.sim_list.filter(s => s.id).map(s => ({ value: s.id, label: `Слот ${s.slot} · ${s.operator || ''}` })),
  ]
})

const dirOptions = [
  { value: 'all', label: 'Все направления' },
  { value: 'outgoing', label: 'Исходящие' },
  { value: 'incoming', label: 'Входящие' },
]

const deviceFilterOptions = computed(() => [
  { value: '', label: 'Все устройства' },
  ...devicesStore.devices.map(d => ({ value: d.device_id, label: d.name })),
])

const statusTabs = computed(() => [
  { id: 'all',        label: 'Все',        count: statusTotals.all },
  { id: 'pending',    label: 'Pending',    count: statusTotals.pending },
  { id: 'processing', label: 'Processing', count: statusTotals.processing },
  { id: 'sent',       label: 'Sent',       count: statusTotals.sent },
  { id: 'delivered',  label: 'Delivered',  count: statusTotals.delivered },
  { id: 'errors',     label: 'Errors',     count: statusTotals.errors },
])

const thStyle = {
  textAlign: 'left',
  padding: '6px 12px',
  height: '26px',
  fontSize: '10px',
  fontWeight: 600,
  color: '#666666',
  textTransform: 'uppercase',
  letterSpacing: '0.06em',
  borderBottom: '1px solid #242424',
  whiteSpace: 'nowrap',
}

const tdStyle = {
  padding: '6px 12px',
  borderBottom: '1px solid #242424',
  color: '#FFFFFF',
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
  color: '#666666',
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
  background: '#202020',
  border: `1px solid ${overLimit.value ? '#E84040' : '#2E2E2E'}`,
  color: '#FFFFFF',
  fontFamily: 'inherit',
  fontSize: '13px',
  resize: 'vertical',
  outline: 'none',
  boxSizing: 'border-box',
}))

const drawerStyle = {
  width: '420px',
  height: '100%',
  background: '#202020',
  borderLeft: '1px solid #2E2E2E',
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

// После каждого fetch обновляем statusTotals: для активного таба берём pagination.total,
// для "all" — дополнительно пересчитываем per-status по текущей странице.
watch(() => sms.smsList, (list) => {
  const tab = statusTab.value
  if (tab === 'all') {
    statusTotals.all = sms.pagination.total
    // пересчитываем остальные только если вся выборка помещается на страницу
    if (list.length === sms.pagination.total) {
      statusTotals.pending    = list.filter(r => r.status === 'pending').length
      statusTotals.processing = list.filter(r => r.status === 'processing').length
      statusTotals.sent       = list.filter(r => r.status === 'sent').length
      statusTotals.delivered  = list.filter(r => r.status === 'delivered').length
      statusTotals.errors     = list.filter(r => r.status === 'send_error' || r.status === 'delivery_error').length
    }
  } else {
    statusTotals[tab] = sms.pagination.total
  }
}, { deep: false })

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
