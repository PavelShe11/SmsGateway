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
      <BaseButton variant="secondary" icon="refresh" hotkey="sms.refresh" @click="refresh">Обновить</BaseButton>
    </div>

    <!-- Tabs -->
    <TabStrip v-model="statusTab" :tabs="statusTabs"/>

    <!-- Table -->
    <div ref="tableContainer" style="flex:1;min-height:0;overflow-x:auto;overflow-y:hidden;background:var(--bg-editor)">
      <EmptyState v-if="!sms.smsList.length && !sms.loading"
        text="// нет сообщений по этим фильтрам"
        hint="Попробуйте сбросить поиск или фильтр по статусу."/>
      <table v-else :class="['az-fit', { 'az-full': fit.full(sms.smsList.length) }]" :style="{ '--row-h': fit.rowH + 'px' }" style="min-width:100%;border-collapse:collapse;font-family:inherit;font-size:13px">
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
        <tbody v-if="sms.skeleton" aria-busy="true">
          <tr v-for="i in fit.count" :key="i">
            <td :style="{ ...tdStyle, width: '32px', paddingRight: 0 }"><span class="az-skel" style="width:14px;height:14px"/></td>
            <td :style="tdStyle"><span class="az-skel" style="width:78px"/></td>
            <td :style="tdStyle"><span class="az-skel" style="width:14px"/></td>
            <td :style="tdStyle"><span class="az-skel" style="width:76px;height:18px"/></td>
            <td :style="tdStyle"><span class="az-skel" style="width:112px"/></td>
            <td class="az-flex" :style="tdStyle"><span class="az-skel" :style="{ width: 40 + (i * 37) % 45 + '%' }"/></td>
            <td :style="tdStyle"><span class="az-skel" style="width:84px"/></td>
            <td :style="tdStyle"><span class="az-skel" style="width:48px"/></td>
            <td :style="tdStyle"/>
          </tr>
        </tbody>
        <TransitionGroup v-else tag="tbody" v-bind="rowMotion">
          <tr v-for="r in sms.smsList" :key="r.id" v-flash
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
            <td class="az-flex" :style="{ ...tdStyle, color: 'var(--fg-muted)' }">{{ r.message }}</td>
            <td :style="tdStyle">
              <button v-if="deviceId(r)" :style="deviceLinkStyle" @click.stop="$router.push('/devices/' + deviceId(r))">{{ deviceName(r) || deviceId(r).slice(0, 8) }}</button>
            </td>
            <td :style="{ ...tdStyle, fontSize: '12px', color: 'var(--fg-muted)' }">
              <div>{{ simSlot(r) }}</div>
              <div v-if="simPhone(r)" style="font-family:'JetBrains Mono',monospace;font-size:11px;margin-top:1px">{{ simPhone(r) }}</div>
            </td>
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
        </TransitionGroup>
      </table>
    </div>

    <!-- Pagination; пока что-то выделено, на её месте — действия над выделенным -->
    <Pagination
      v-if="!selected.size"
      :page="sms.pagination.page"
      :total-pages="totalPages"
      :total="sms.pagination.total"
      :page-size="sms.pagination.page_size"
      @page="goToPage"
    />
    <BulkBar
      :count="selected.size"
      :total="sms.smsList.length"
      :actions="bulkActions"
      @select-all="selectAll"
      @clear="clearSel"
    />
    </div>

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
              <div style="font-size:12px;color:var(--fg);margin-top:2px">{{ simSlot(detail) }}</div>
              <div v-if="simPhone(detail)" style="font-family:'JetBrains Mono',monospace;font-size:11px;color:var(--fg-muted);margin-top:1px">{{ simPhone(detail) }}</div>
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
import { ref, computed, watch, onMounted } from 'vue'
import { useRoute } from 'vue-router'
import { useEscLayer } from '../composables/hotkeys'
import KeyHint from '../components/hotkeys/KeyHint.vue'
import { useSmsStore } from '../stores/sms'
import { useDevicesStore } from '../stores/devices'
import { useScreenData } from '../composables/useScreenData'
import { useFitRows } from '../composables/useFitRows'
import { useRowMotion, vFlash } from '../composables/rowMotion'
import { useSelection } from '../composables/useSelection'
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

const tableContainer = ref(null)
const fit = useFitRows(tableContainer)
const rowMotion = useRowMotion(() => sms.smsList.map(r => r.id))

// Страница — столько SMS, сколько влезает; при ресайзе первая строка страницы остаётся на экране.
function applyPageSize(n) {
  const p = sms.pagination
  p.page = Math.floor((p.page - 1) * p.page_size / n) + 1
  p.page_size = n
}
function fitPageSize(n) {
  applyPageSize(n)
  sms.fetchSms({ withSkeleton: !sms.smsList.length })
}
watch(() => fit.count, n => { if (n !== sms.pagination.page_size) fitPageSize(n) })

const phoneNumber = ref('')
const messageText = ref('')
const selectedDevice = ref('')
const selectedSim = ref('-2')
// Фильтры живут в сторе и переживают уход со страницы: контролы стартуют с них, иначе после возврата
// показывали бы «Все», а список оставался отфильтрованным прежним фильтром.
const searchQuery = ref(sms.filters.search)
const statusTab = ref(sms.filters.status.length > 1 ? 'errors' : sms.filters.status[0] ?? 'all')
const dirFilter = ref(sms.filters.direction ?? 'all')
const deviceFilter = ref(sms.filters.device ?? '')
const hovered = ref(null)
const detail = ref(null)

const route = useRoute()
useEscLayer(() => !!detail.value, () => { detail.value = null })
// поиск по ссылке: /sms?q=…
watch(() => route.query.q, q => { if (q != null) searchQuery.value = String(q) }, { immediate: true })
const { selected, toggleSel, selectAll, clearSel } = useSelection(() => sms.smsList.map(r => r.id))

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
  sms.fetchSms({ withSkeleton: true })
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

async function refresh() {
  await sms.reload({ withSkeleton: true })
  emitToast(sms.error ? { text: 'Не удалось обновить список', kind: 'error' } : { text: 'Список обновлён' })
}

async function bulkCancel() {
  const ids = [...selected.value]
  for (const id of ids) {
    try { await sms.cancel(id, false) } catch {}
  }
  await sms.reload()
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
  await sms.reload()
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

function tookSim(r) {
  if (!r.sim_took_id) return null
  const dev = devicesStore.devices.find(d => d.device_id === r.device_took_id)
  return dev?.sim_list?.find(s => s.id === r.sim_took_id) || null
}

function simSlot(r) {
  if (r.sim_took_slot == null) return '—'
  const operator = tookSim(r)?.operator
  return `Слот ${r.sim_took_slot}${operator ? ` · ${operator}` : ''}`
}

function simPhone(r) {
  return tookSim(r)?.phone_number || ''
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
    sms.reload({ withSkeleton: true })
  }, 300)
})

watch(statusTab, (val) => {
  if (val === 'all')         sms.filters.status = []
  else if (val === 'errors') sms.filters.status = ['send_error', 'delivery_error']
  else                       sms.filters.status = [val]
  sms.pagination.page = 1
  sms.fetchSms({ withSkeleton: true })
})

watch(dirFilter, (val) => {
  sms.filters.direction = val === 'all' ? null : val
  sms.pagination.page = 1
  sms.reload({ withSkeleton: true })
})

watch(deviceFilter, (val) => {
  sms.filters.device = val || null
  sms.pagination.page = 1
  sms.reload({ withSkeleton: true })
})

useScreenData({
  key: 'sms',
  kinds: ['sms'],
  hasData: () => sms.smsList.length > 0,
  load: async ({ silent }) => {
    applyPageSize(fit.count) // сразу под высоту таблицы — watch выше не пошлёт второй запрос
    await sms.reload({ withSkeleton: !silent })
    return !sms.error
  },
})

// Все устройства — для выбора устройства и SIM, фильтра и имён в строках. Очередь в подписи
// выбора устройства меняют SMS, поэтому и по событию sms.
useScreenData({
  key: 'devices:all',
  kinds: ['device', 'sms'],
  hasData: () => devicesStore.devices.length > 0,
  load: async () => { await devicesStore.fetchDevices(); return !devicesStore.error },
})
</script>
