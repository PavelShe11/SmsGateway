<template>
  <div class="az-page" style="flex:1;display:flex;flex-direction:column;background:var(--bg-page);color:var(--fg);min-height:0;position:relative">

    <!-- Send form -->
    <div style="padding:14px 16px;background:var(--bg-card);border:1px solid var(--border-sub);border-radius:10px;flex-shrink:0;display:flex;flex-direction:column;gap:8px">
      <div style="font-size:11px;font-weight:700;color:var(--fg-muted);text-transform:uppercase;letter-spacing:0.06em;margin-bottom:4px">Отправить сообщение</div>
      <div class="az-send-grid">
        <BaseInput v-model="phoneNumber" placeholder="+7 921 555 0142" icon="smartphone" mono full hotkey="sms.phone"/>
        <div>
          <textarea
            v-model="messageText"
            maxlength="300"
            placeholder="Текст сообщения..."
            :style="textareaStyle"
          />
          <div :style="{
            fontSize:'11px', fontFamily:'\'JetBrains Mono\',monospace', marginTop:'2px',
            color: overLimit ? 'var(--sem-error)' : (messageText.length > 240 ? 'var(--sem-warning)' : 'var(--fg-muted)'),
            display:'flex', alignItems:'center', justifyContent:'flex-end'
          }">
            <span>{{ messageText.length }}/300</span>
          </div>
        </div>
        <BaseSelect v-model="selectedDevice" :options="deviceOptions" full :disabled="noDevices"/>
        <BaseSelect v-model="selectedSim" :options="simOptions" full/>
        <BaseButton variant="primary" icon="send" hotkey="sms.send" :disabled="!canSend" @click="handleSend">
          Отправить
        </BaseButton>
      </div>
      <div v-if="noDevices" style="font-size:11px;color:var(--sem-warning);font-family:'JetBrains Mono',monospace;display:flex;align-items:center;gap:5px">
        <AppIcon name="alertTriangle" :size="11" color="currentColor"/>
        Нет онлайн-устройств — подключите устройство, чтобы отправить.
      </div>
      <div v-else-if="hasInactiveOnly" style="font-size:11px;color:var(--sem-warning);font-family:'JetBrains Mono',monospace;display:flex;align-items:center;gap:5px">
        <AppIcon name="alertTriangle" :size="11" color="currentColor"/>
        Все устройства деактивированы — включите устройство в настройках.
      </div>
    </div>

    <div class="az-table-card">
    <!-- Filter row -->
    <div class="az-filter-row" style="display:flex;align-items:center;gap:8px;padding:10px 16px;border-bottom:1px solid var(--border-sub)">
      <BaseInput v-model="searchQuery" icon="search" placeholder="Поиск по номеру или тексту..." :style="{ width: '240px' }" hotkey="sms.search"/>
      <BaseSelect v-model="dirFilter" :options="dirOptions"/>
      <BaseSelect v-model="deviceFilter" :options="deviceFilterOptions"/>
      <span class="hide-mobile" style="flex:1"/>
      <BaseButton variant="secondary" icon="refresh" hotkey="sms.refresh" @click="sms.fetchSms()">Обновить</BaseButton>
    </div>

    <!-- Tabs -->
    <TabStrip v-model="statusTab" :tabs="statusTabs"/>

    <!-- Table -->
    <div ref="tableContainer" style="flex:1;min-height:0;overflow:auto;background:var(--bg-editor)">
      <EmptyState v-if="!sms.smsList.length"
        text="// нет сообщений по этим фильтрам"
        hint="Попробуйте сбросить поиск или фильтр по статусу."/>
      <table v-else style="min-width:100%;border-collapse:collapse;font-family:inherit;font-size:13px">
        <thead>
          <tr style="background:var(--bg-gutter);position:sticky;top:0;z-index:1">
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
            <td colspan="9" style="padding:24px;text-align:center;color:var(--fg-muted);font-family:'JetBrains Mono',monospace">// загрузка...</td>
          </tr>
          <tr v-for="r in sms.smsList" :key="r.id"
            @click="onRowClick(r)"
            @mouseenter="hovered = r.id" @mouseleave="hovered = null"
            :style="{ background: selected.has(r.id) ? 'rgba(255,100,0,0.07)' : (hovered === r.id ? 'var(--row-hover)' : 'transparent'), cursor: 'pointer' }">
            <td :style="{ ...tdStyle, width: '32px', paddingRight: 0 }">
              <BaseCheckbox :checked="selected.has(r.id)" @click="toggleSel(r.id)"/>
            </td>
            <td :style="{ ...tdStyle, fontFamily: '\'JetBrains Mono\', monospace', fontSize: '12px', color: 'var(--fg-muted)', whiteSpace: 'nowrap' }">{{ formatTime(r.created_at) }}</td>
            <td :style="tdStyle">
              <AppIcon :name="r.direction === 'incoming' ? 'arrowDownLeft' : 'arrowUpRight'" :size="14"
                :color="r.direction === 'incoming' ? 'var(--sem-info)' : 'var(--fg-muted)'"/>
            </td>
            <td :style="tdStyle">
              <StatusChip :status="r.status" size="sm"/>
            </td>
            <td :style="{ ...tdStyle, fontFamily: '\'JetBrains Mono\', monospace', fontSize: '12px', color: 'var(--fg)', whiteSpace: 'nowrap' }">{{ r.correspondent_phone_number }}</td>
            <td :style="{ ...tdStyle, color: 'var(--fg-muted)', maxWidth: '360px', overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap' }">{{ r.message }}</td>
            <td :style="tdStyle">
              <button v-if="deviceId(r)" :style="deviceLinkStyle" @click.stop="$router.push('/devices/' + deviceId(r))">{{ deviceName(r) || deviceId(r).slice(0, 8) }}</button>
            </td>
            <td :style="{ ...tdStyle, fontFamily: '\'JetBrains Mono\', monospace', fontSize: '12px', color: 'var(--fg-muted)' }">{{ simSlot(r) }}</td>
            <td :style="tdStyle">
              <div style="display:flex;gap:2px;justify-content:flex-end">
                <button v-if="r.status === 'pending'" @click.stop="cancel(r)" title="Отменить" :style="actionBtnStyle" @mouseenter="e => e.currentTarget.style.background = 'var(--border-str)'" @mouseleave="e => e.currentTarget.style.background = 'transparent'">
                  <AppIcon name="ban" :size="12" color="currentColor"/>
                </button>
                <button @click.stop="copyText(r)" title="Копировать" :style="actionBtnStyle" @mouseenter="e => e.currentTarget.style.background = 'var(--border-str)'" @mouseleave="e => e.currentTarget.style.background = 'transparent'">
                  <AppIcon name="copy" :size="12" color="currentColor"/>
                </button>
                <button @click.stop="remove(r)" title="Удалить" :style="{ ...actionBtnStyle, color: 'var(--sem-error)' }" @mouseenter="e => e.currentTarget.style.background = 'var(--border-str)'" @mouseleave="e => e.currentTarget.style.background = 'transparent'">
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
    </div>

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
        <div @click.stop :style="drawerStyle" class="sms-drawer-panel" data-hk-layer="drawer">
        <div style="padding:10px 14px;border-bottom:1px solid var(--border-sub);display:flex;align-items:center;justify-content:space-between">
          <div style="font-family:'JetBrains Mono',monospace;font-size:12px;color:var(--fg-muted)">SMS #{{ detail.id }}</div>
          <span style="display:inline-flex;align-items:center;gap:6px">
            <KeyHint id="esc"/>
            <button @click="detail = null" title="Закрыть (Esc)" style="background:transparent;border:none;color:var(--fg-muted);cursor:pointer;padding:4px;display:inline-flex">
              <AppIcon name="x" :size="14" color="currentColor"/>
            </button>
          </span>
        </div>
        <div style="padding:14px;flex:1;overflow:auto;display:flex;flex-direction:column;gap:14px">
          <StatusChip :status="detail.status"/>
          <div>
            <div style="font-size:11px;color:var(--fg-muted);text-transform:uppercase;letter-spacing:0.06em;font-weight:600">Телефон</div>
            <div style="font-family:'JetBrains Mono',monospace;color:var(--fg);font-size:13px;margin-top:2px">{{ detail.correspondent_phone_number }}</div>
          </div>
          <div>
            <div style="font-size:11px;color:var(--fg-muted);text-transform:uppercase;letter-spacing:0.06em;font-weight:600">Текст</div>
            <div style="font-size:13px;color:var(--fg);margin-top:4px;padding:8px;background:var(--bg-editor);border:1px solid var(--border-sub);border-radius:4px;line-height:1.5;white-space:pre-wrap">{{ detail.message }}</div>
          </div>
          <div style="display:grid;grid-template-columns:1fr 1fr;gap:10px">
            <div>
              <div style="font-size:11px;color:var(--fg-muted);text-transform:uppercase;letter-spacing:0.06em;font-weight:600">Устройство</div>
              <div style="font-size:12px;color:var(--fg);margin-top:2px">{{ deviceName(detail) || '—' }}</div>
            </div>
            <div>
              <div style="font-size:11px;color:var(--fg-muted);text-transform:uppercase;letter-spacing:0.06em;font-weight:600">SIM</div>
              <div style="font-family:'JetBrains Mono',monospace;font-size:12px;color:var(--fg);margin-top:2px">{{ simSlot(detail) }}</div>
            </div>
          </div>
          <div v-if="detail.error" style="padding:8px;background:rgba(232,64,64,0.08);border:1px solid color-mix(in srgb, var(--sem-error) 33%, transparent);border-radius:4px">
            <div style="font-size:11px;color:var(--sem-error);text-transform:uppercase;letter-spacing:0.06em;font-weight:600">Ошибка</div>
            <div style="font-size:12px;color:var(--fg);margin-top:2px;font-family:'JetBrains Mono',monospace">{{ detail.error }}</div>
          </div>
        </div>
        <div style="padding:10px;border-top:1px solid var(--border-sub);display:flex;gap:6px;justify-content:flex-end">
          <BaseButton v-if="detail.status === 'pending'" variant="destructive" icon="ban" hotkey="ctx.pause" @click="cancel(detail); detail = null">Отменить</BaseButton>
          <BaseButton variant="secondary" icon="copy" hotkey="ctx.copy" @click="copyText(detail)">Копировать</BaseButton>
          <BaseButton variant="destructive" icon="trash" hotkey="ctx.delete" @click="remove(detail); detail = null">Удалить</BaseButton>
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
import { useRoute } from 'vue-router'
import { useEscLayer } from '../composables/hotkeys'
import KeyHint from '../components/hotkeys/KeyHint.vue'
import { useSmsStore } from '../stores/sms'
import { useDevicesStore } from '../stores/devices'
import { useServerEvents } from '../composables/useServerEvents'
import StatusChip from '../components/ui/StatusChip.vue'
import BaseButton from '../components/ui/BaseButton.vue'
import BaseInput from '../components/ui/BaseInput.vue'
import BaseSelect from '../components/ui/BaseSelect.vue'
import BaseCheckbox from '../components/ui/BaseCheckbox.vue'
import BulkBar from '../components/ui/BulkBar.vue'
import Pagination from '../components/ui/Pagination.vue'
import TabStrip from '../components/ui/TabStrip.vue'
import EmptyState from '../components/ui/EmptyState.vue'
import AppIcon from '../components/ui/AppIcon.vue'
import { emitToast } from '../composables/useToast'
import { thStyle, tdStyle } from '../components/ui/tableStyles'

const sms = useSmsStore()
const devicesStore = useDevicesStore()
const { on } = useServerEvents()
let unsubscribe = []

const tableContainer = ref(null)
let ro = null
let recalcInFlight = false

// Формула по замеру шапки/строки — только грубая первая прикидка (нужна,
// когда в DOM ещё нет ни одной реальной строки для замера, на самой первой
// загрузке). border-collapse, иконки и моно-шрифт всё равно её собьют — после
// каждого реального рендера проверяем факт (scrollHeight) и тянем/убираем
// page_size на 1 запросом, пока не сойдётся: как на дашборде, только тут
// строки постранично тянутся с сервера, а не режутся на клиенте, поэтому
// сходимся циклом из реальных фетчей, а не за один клиентский проход.
async function recalcPageSize() {
  if (recalcInFlight || !tableContainer.value) return
  recalcInFlight = true
  try {
    const el = tableContainer.value

    if (sms.smsList.length === 0) {
      const headEl = el.querySelector('thead tr')
      const headH = headEl ? headEl.getBoundingClientRect().height : 30
      sms.pagination.page_size = Math.max(5, Math.floor((el.getBoundingClientRect().height - headH) / 44))
      sms.pagination.page = 1
      await sms.fetchSms()
      await nextTick()
    }

    for (let i = 0; i < 20; i++) {
      if (el.scrollHeight > el.clientHeight && sms.pagination.page_size > 5) {
        sms.pagination.page_size -= 1
        await sms.fetchSms()
        await nextTick()
        continue
      }
      const rowH = el.querySelector('tbody tr')?.getBoundingClientRect().height
      if (rowH && el.clientHeight - el.scrollHeight >= rowH) {
        sms.pagination.page_size += 1
        await sms.fetchSms()
        await nextTick()
        continue
      }
      break
    }
  } finally {
    recalcInFlight = false
  }
}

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

const route = useRoute()
useEscLayer(() => !!detail.value, () => { detail.value = null })
// поиск из палитры (⌘K → «Искать … в сообщениях»): /sms?q=…
watch(() => route.query.q, q => { if (q != null) searchQuery.value = String(q) }, { immediate: true })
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
    try { await sms.cancel(id, false) } catch {}
  }
  await sms.fetchSms()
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
    try { await sms.remove(id, false) } catch {}
  }
  await sms.fetchSms()
  emitToast({ text: `Удалено ${ids.length}` })
  clearSel()
}

const overLimit = computed(() => messageText.value.length > 300)
const onlineDevices = computed(() => devicesStore.devices.filter(d => d.is_online))
const noDevices = computed(() => onlineDevices.value.length === 0)
const hasInactiveOnly = computed(() => !noDevices.value && onlineDevices.value.every(d => !d.is_active))
const canSend = computed(() => phoneNumber.value && messageText.value && !overLimit.value && !noDevices.value)

const deviceOptions = computed(() => [
  { value: '', label: 'Авто' },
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
    ...dev.sim_list.filter(s => s.id).map(s => ({
      value: s.id,
      label: `Слот ${s.slot} · ${s.operator || ''}${s.phone_number ? ` · ${s.phone_number}` : ''}`,
    })),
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
  { id: 'all',        label: 'Все',        count: sms.counters.total },
  { id: 'pending',    label: 'Pending',    count: sms.counters.pending },
  { id: 'processing', label: 'Processing', count: sms.counters.processing },
  { id: 'sent',       label: 'Sent',       count: sms.counters.sent },
  { id: 'delivered',  label: 'Delivered',  count: sms.counters.delivered },
  { id: 'errors',     label: 'Errors',     count: sms.counters.send_error + sms.counters.delivery_error },
])

const deviceLinkStyle = {
  background: 'transparent', border: 'none', padding: 0, cursor: 'pointer',
  color: 'var(--accent)', fontSize: '12px', fontFamily: 'inherit', whiteSpace: 'nowrap',
}

const actionBtnStyle = {
  width: '24px',
  height: '24px',
  padding: 0,
  borderRadius: '6px',
  border: 'none',
  background: 'transparent',
  cursor: 'pointer',
  color: 'var(--fg-muted)',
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
  background: 'var(--bg-card)',
  border: `1px solid ${overLimit.value ? 'var(--sem-error)' : 'var(--border-str)'}`,
  color: 'var(--fg)',
  fontFamily: 'inherit',
  fontSize: '13px',
  resize: 'vertical',
  outline: 'none',
  boxSizing: 'border-box',
}))

const drawerStyle = {
  width: '400px',
  height: '100%',
  background: 'var(--bg-card)',
  borderLeft: '1px solid var(--border-str)',
  display: 'flex',
  flexDirection: 'column',
}

function formatTime(ts) {
  if (!ts) return '—'
  const d = new Date(typeof ts === 'number' ? ts * 1000 : ts)
  return d.toLocaleTimeString('ru-RU', { hour: '2-digit', minute: '2-digit', second: '2-digit' })
}

const deviceId = r => r.device_took_id || r.requested_device_id || ''

function deviceName(r) {
  return r.device_took_name || (() => {
    const id = r.device_took_id || r.requested_device_id
    return devicesStore.devices.find(d => d.device_id === id)?.name || ''
  })()
}

function simSlot(r) {
  if (r.sim_took_slot != null) return `Slot ${r.sim_took_slot}`
  return '—'
}

async function handleSend() {
  const payload = { correspondent_phone_number: phoneNumber.value, message: messageText.value }
  if (selectedDevice.value) payload.requested_device_id = selectedDevice.value
  if (selectedSim.value && selectedSim.value !== '-2') payload.requested_sim_id = selectedSim.value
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

  unsubscribe.push(on('sms', () => sms.fetchSms()))
})

onUnmounted(() => {
  ro?.disconnect()
  unsubscribe.forEach(off => off())
  unsubscribe = []
})
</script>
