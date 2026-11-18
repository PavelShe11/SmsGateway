<template>
  <div class="az-page" style="flex:1;display:flex;flex-direction:column;background:var(--bg-page);color:var(--fg);min-height:0">

    <div class="az-table-card">
    <!-- Toolbar -->
    <div class="az-filter-row" style="padding:10px 16px;border-bottom:1px solid var(--border-sub);display:flex;gap:8px;align-items:center">
      <BaseInput v-model="q" icon="search" :placeholder="uiText.common.searchDevicePlaceholder" :style="{ width: '280px' }"/>
      <span class="hide-mobile" style="flex:1"/>
      <BaseButton variant="secondary" icon="refresh" hotkey="devices.refresh" @click="refresh">{{ uiText.common.refresh }}</BaseButton>
      <BaseButton variant="primary" icon="plus" hotkey="devices.connect" @click="showModal = true">{{ uiText.devices.connect }}</BaseButton>
    </div>

    <TabStrip v-model="query.status" :tabs="tabs"/>

    <!-- Table -->
    <div ref="tableWrap" style="flex:1;min-height:0;overflow-x:auto;overflow-y:hidden;background:var(--bg-editor)">
      <EmptyState v-if="rows.length === 0"
        :has-data="counts.all > 0"
        :text="uiText.devices.empty"
        :hint="uiText.devices.emptyHint"/>
      <table v-else :class="['az-fit', { 'az-full': fit.full(rows.length) }]" :style="{ '--row-h': fit.rowH + 'px' }" style="min-width:100%;border-collapse:collapse;font-family:inherit;font-size:12px">
        <thead>
          <tr style="background:var(--bg-gutter);position:sticky;top:0;z-index:1">
            <th :style="{ ...thStyle, width: '32px', paddingRight: 0 }">
              <BaseCheckbox
                :checked="selected.size === rows.length && rows.length > 0"
                :indeterminate="selected.size > 0 && selected.size < rows.length"
                @click="selected.size === rows.length ? clearSel() : selectAll()"
              />
            </th>
            <th :style="thStyle">{{ uiText.common.deviceHeader }}</th>
            <th :style="thStyle">{{ uiText.common.id }}</th>
            <th :style="thStyle">{{ uiText.common.statusHeader }}</th>
            <th :style="thStyle">{{ uiText.devices.batteryHeader }}</th>
            <th :style="thStyle">{{ uiText.devices.queueHeader }}</th>
            <th :style="thStyle">{{ uiText.common.sim }}</th>
            <th :style="thStyle">{{ uiText.devices.lastSeenHeader }}</th>
            <th :style="thStyle"/>
          </tr>
        </thead>
        <TransitionGroup tag="tbody" v-bind="rowMotion">
          <tr v-if="store.pageLoading && !rows.length" key="loading">
            <td colspan="9" style="padding:24px;text-align:center;color:var(--fg-muted);font-family:'JetBrains Mono',monospace">{{ uiText.common.loadingComment }}</td>
          </tr>
          <tr v-for="d in rows" :key="d.device_id" v-flash
            @click="onRowClick(d)"
            @mouseenter="hovered = d.device_id" @mouseleave="hovered = null"
            :style="{ background: selected.has(d.device_id) ? 'rgba(255,100,0,0.07)' : (hovered === d.device_id ? 'var(--row-hover)' : 'transparent'), cursor: 'pointer' }">
            <td :style="{ ...tdStyle, width: '32px', paddingRight: 0 }">
              <BaseCheckbox :checked="selected.has(d.device_id)" @click="toggleSel(d.device_id)"/>
            </td>
            <td class="az-flex" :style="tdStyle"><span style="color:var(--fg);font-weight:500">{{ d.name }}</span></td>
            <td :style="{ ...tdStyle, fontFamily: '\'JetBrains Mono\', monospace', fontSize: '11px', color: 'var(--fg-muted)' }">{{ d.short_id }}</td>
            <td :style="tdStyle">
              <span :style="{ display:'inline-flex', alignItems:'center', gap:'4px', fontSize:'11px', color: !d.is_online ? 'var(--fg-disabled)' : 'var(--sem-success)', fontWeight: 600 }">
                <span :style="{ width:'6px', height:'6px', borderRadius:'50%', background: !d.is_online ? 'var(--fg-disabled)' : 'var(--sem-success)' }"/>
                {{ !d.is_online ? uiText.common.offline : uiText.common.online }}
                <span v-if="!d.is_active" style="margin-left:6px;color:var(--sem-warning)">{{ uiText.devices.inactiveShort }}</span>
              </span>
            </td>
            <td :style="tdStyle">
              <template v-if="d.is_online">
                <span :style="{ display:'inline-flex', alignItems:'center', gap:'6px', color: batteryColor(d.battery), fontFamily:'\'JetBrains Mono\',monospace', fontSize:'12px' }">
                  <AppIcon v-if="d.is_charging" name="zap" :size="11" color="currentColor"/>
                  {{ uiText.common.percentage(d.battery) }}
                </span>
              </template>
              <span v-else style="color:var(--fg-disabled)">{{ uiText.common.unavailable }}</span>
            </td>
            <td :style="{ ...tdStyle, fontFamily: '\'JetBrains Mono\', monospace', fontSize: '12px', color: d.is_online && d.queue > 0 ? '#FF6400' : 'var(--fg-muted)' }">
              {{ d.is_online ? d.queue : uiText.common.unavailable }}
            </td>
            <td :style="{ ...tdStyle, fontSize: '12px', color: 'var(--fg-muted)' }">{{ simListText(d) }}</td>
            <td :style="{ ...tdStyle, fontSize: '11px', color: 'var(--fg-muted)' }">{{ formatLastSeen(d.last_online_date, d.is_online) }}</td>
            <td :style="tdStyle">
              <div style="display:flex;gap:2px">
                <button @click.stop="toggleActive(d)" :title="d.is_active ? uiText.devices.deactivate : uiText.devices.activate" :style="actionBtnStyle">
                  <AppIcon :name="d.is_active ? 'pause' : 'play'" :size="12" color="currentColor"/>
                </button>
                <button @click.stop="confirmRemove(d)" :title="uiText.common.unbind" :style="{ ...actionBtnStyle, color: 'var(--sem-error)' }">
                  <AppIcon name="unlink" :size="12" color="currentColor"/>
                </button>
              </div>
            </td>
          </tr>
        </TransitionGroup>
      </table>
    </div>

    <!-- пока что-то выделено, на месте пагинации — действия над выделенным -->
    <Pagination v-if="!selected.size" :page="query.page" :total-pages="totalPages" :total="total" :page-size="fit.count" @page="query.page = $event"/>
    <BulkBar
      :count="selected.size"
      :total="rows.length"
      :actions="bulkActions"
      @select-all="selectAll"
      @clear="clearSel"
    />
    </div>

    <BindDeviceModal v-if="showModal" @close="showModal = false"/>

    <JbConfirm
      :open="!!pendingDelete"
      :title="uiText.common.unbindDeviceTitle"
      :body="uiText.common.unbindDeviceBody(pendingDelete?.name)"
      :confirm-label="uiText.common.unbind"
      destructive
      @cancel="pendingDelete = null"
      @confirm="doDelete"
    />
  </div>
</template>

<script setup>
import { uiText } from '../resources/uiText.js'
import { ref, computed, watch } from 'vue'
import { useRouter } from 'vue-router'
import { useDevicesStore } from '../stores/devices'
import BindDeviceModal from '../components/devices/BindDeviceModal.vue'
import BaseButton from '../components/ui/BaseButton.vue'
import BaseInput from '../components/ui/BaseInput.vue'
import BaseCheckbox from '../components/ui/BaseCheckbox.vue'
import BulkBar from '../components/ui/BulkBar.vue'
import TabStrip from '../components/ui/TabStrip.vue'
import Pagination from '../components/ui/Pagination.vue'
import { useFitRows } from '../composables/useFitRows'
import { useRowMotion, vFlash } from '../composables/rowMotion'
import { useSelection } from '../composables/useSelection'
import EmptyState from '../components/ui/EmptyState.vue'
import JbConfirm from '../components/ui/JbConfirm.vue'
import AppIcon from '../components/ui/AppIcon.vue'
import { emitToast } from '../composables/useToast'
import { thStyle, tdStyle } from '../components/ui/tableStyles'
import { useScreenData } from '../composables/useScreenData'

const store = useDevicesStore()
const router = useRouter()
const showModal = ref(false)

// Вкладка, поиск и страница — в сторе вместе со строками (store.query).
const query = store.query
const q = ref(query.search)
const hovered = ref(null)
const pendingDelete = ref(null)

function onRowClick(d) {
  if (selected.value.size > 0) { toggleSel(d.device_id); return }
  router.push(`/devices/${d.device_id}`)
}

const bulkActions = computed(() => [
  { label: uiText.devices.disconnect, icon: 'ban', danger: true, onClick: async () => {
    const ids = [...selected.value]
    for (const id of ids) {
      try { await store.updateDevice(id, { is_active: false }) } catch {}
    }
    emitToast({ text: uiText.devices.disconnectedCount(ids.length) })
    clearSel()
  }},
  { label: uiText.common.unbind, icon: 'unlink', danger: true, onClick: async () => {
    const ids = [...selected.value]
    for (const id of ids) {
      try { await store.removeDevice(id) } catch {}
    }
    emitToast({ text: uiText.devices.unboundCount(ids.length) })
    clearSel()
  }},
])

const tabs = computed(() => [
  { id: 'all',      label: uiText.common.all,          count: counts.value.all },
  { id: 'online',   label: uiText.common.onlineTitle,       count: counts.value.online },
  { id: 'offline',  label: uiText.common.offlineTitle,      count: counts.value.offline },
  { id: 'active',   label: uiText.devices.active,     count: counts.value.active },
  { id: 'inactive', label: uiText.devices.inactive,   count: counts.value.inactive },
])

const rows = computed(() => store.page?.list ?? [])
const counts = computed(() => store.page?.counts ?? { all: 0, online: 0, offline: 0, active: 0, inactive: 0 })
const total = computed(() => counts.value[query.status] ?? 0)
const { selected, toggleSel, selectAll, clearSel } = useSelection(() => rows.value.map(d => d.device_id))

const tableWrap = ref(null)
const fit = useFitRows(tableWrap)
const totalPages = computed(() => Math.max(1, Math.ceil(total.value / fit.count)))
const rowMotion = useRowMotion(() => rows.value.map(d => d.device_id))

// Размер страницы, с которым запрошены текущие строки: ресайз перезапрашивает, только если
// влезает другое число строк (первый замер после открытия обычно совпадает с прошлым).
let requestedSize = store.page?.pagination.page_size
function load() {
  requestedSize = fit.count
  return store.fetchPage({
    page: query.page,
    page_size: fit.count,
    status: query.status,
    ...(query.search && { search: query.search }),
  }).then(() => !store.error)
}

// Поиск уходит на сервер после паузы в наборе, как на странице SMS.
let searchTimer = null
watch(q, v => {
  clearTimeout(searchTimer)
  searchTimer = setTimeout(() => { query.search = v.trim() }, 300)
})
watch(() => [query.status, query.search], () => {
  if (query.page !== 1) query.page = 1 // перезапросит watch страницы ниже
  else load()
})
watch(() => query.page, () => load())
watch(() => fit.count, n => { if (n !== requestedSize) load() })
// После отвязки устройств последняя страница могла опустеть.
watch(totalPages, n => { if (query.page > n) query.page = n })

useScreenData({ key: 'devices', kinds: ['device', 'sms'], load, hasData: () => store.page != null })

const actionBtnStyle = {
  width: '22px',
  height: '22px',
  padding: 0,
  borderRadius: '3px',
  border: 'none',
  background: 'transparent',
  cursor: 'pointer',
  color: 'var(--fg-muted)',
  display: 'inline-flex',
  alignItems: 'center',
  justifyContent: 'center',
}

function stripColor(d) {
  if (!d.is_online) return 'var(--fg-disabled)'
  if (!d.is_active) return 'var(--sem-warning)'
  return 'var(--sem-success)'
}

function batteryColor(b) {
  if (b == null) return 'var(--fg-muted)'
  if (b <= 20) return 'var(--sem-error)'
  if (b <= 40) return 'var(--sem-warning)'
  return 'var(--sem-success)'
}

function simListText(d) {
  return (d.sim_list || [])
    .map(s => [s.operator || uiText.common.slot(s.slot), s.phone_number].filter(Boolean).join(' '))
    .join(' · ') || uiText.common.unavailable
}

function formatLastSeen(ts, isOnline) {
  if (isOnline) return uiText.devices.now
  if (!ts) return uiText.devices.never
  const d = new Date(ts * 1000)
  const p = (n) => String(n).padStart(2, '0')
  return `${p(d.getDate())}.${p(d.getMonth() + 1)}.${d.getFullYear()} ${p(d.getHours())}:${p(d.getMinutes())}`
}

async function toggleActive(d) {
  try {
    await store.updateDevice(d.device_id, { is_active: !d.is_active })
    emitToast({ text: !d.is_active ? uiText.common.deviceActivated : uiText.common.deviceDeactivated })
  } catch {
    emitToast({ text: uiText.devices.updateDeviceFailed, kind: 'error' })
  }
}

function confirmRemove(d) {
  pendingDelete.value = d
}

async function doDelete() {
  if (!pendingDelete.value) return
  const name = pendingDelete.value.name
  try {
    await store.removeDevice(pendingDelete.value.device_id)
    emitToast({ text: uiText.common.deviceUnbound(name) })
  } catch {
    emitToast({ text: uiText.common.unbindFailed, kind: 'error' })
  }
  pendingDelete.value = null
}

async function refresh() {
  await load()
  emitToast(store.error ? { text: uiText.common.refreshListFailed, kind: 'error' } : { text: uiText.common.listUpdated })
}
</script>
