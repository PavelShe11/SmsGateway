<template>
  <div class="az-page" style="flex:1;display:flex;flex-direction:column;background:var(--bg-page);color:var(--fg);min-height:0">

    <div class="az-table-card">
    <!-- Toolbar -->
    <div class="az-filter-row" style="padding:10px 16px;border-bottom:1px solid var(--border-sub);display:flex;gap:8px;align-items:center">
      <BaseInput v-model="q" icon="search" placeholder="Поиск по имени или ID..." :style="{ width: '280px' }"/>
      <span class="hide-mobile" style="flex:1"/>
      <BaseButton variant="secondary" icon="refresh" hotkey="devices.refresh" @click="refresh">Обновить</BaseButton>
      <BaseButton variant="primary" icon="plus" hotkey="devices.connect" @click="showModal = true">Подключить</BaseButton>
    </div>

    <TabStrip v-model="filter" :tabs="tabs"/>

    <!-- Table -->
    <div ref="tableWrap" style="flex:1;min-height:0;overflow-x:auto;overflow-y:hidden;background:var(--bg-editor)">
      <EmptyState v-if="filtered.length === 0"
        :has-data="store.devices.length > 0"
        text="// устройств не найдено"
        hint="Попробуйте другой фильтр или подключите новое устройство."/>
      <table v-else :class="['az-fit', { 'az-full': fit.full(pageRows.length) }]" :style="{ '--row-h': fit.rowH + 'px' }" style="min-width:100%;border-collapse:collapse;font-family:inherit;font-size:12px">
        <thead>
          <tr style="background:var(--bg-gutter);position:sticky;top:0;z-index:1">
            <th :style="{ ...thStyle, width: '32px', paddingRight: 0 }">
              <BaseCheckbox
                :checked="selected.size === filtered.length && filtered.length > 0"
                :indeterminate="selected.size > 0 && selected.size < filtered.length"
                @click="selected.size === filtered.length ? clearSel() : selectAll()"
              />
            </th>
            <th :style="thStyle">УСТРОЙСТВО</th>
            <th :style="thStyle">ID</th>
            <th :style="thStyle">СТАТУС</th>
            <th :style="thStyle">БАТАРЕЯ</th>
            <th :style="thStyle">ОЧЕРЕДЬ</th>
            <th v-if="isWeightedRR" :style="thStyle">ВЕС</th>
            <th :style="thStyle">SIM</th>
            <th :style="thStyle">БЫЛО В СЕТИ</th>
            <th :style="thStyle"/>
          </tr>
        </thead>
        <TransitionGroup tag="tbody" v-bind="rowMotion">
          <tr v-if="store.loading && !store.devices.length" key="loading">
            <td colspan="10" style="padding:24px;text-align:center;color:var(--fg-muted);font-family:'JetBrains Mono',monospace">// загрузка...</td>
          </tr>
          <tr v-for="d in pageRows" :key="d.device_id" v-flash
            @click="onRowClick(d)"
            @mouseenter="hovered = d.device_id" @mouseleave="hovered = null"
            :style="{ background: selected.has(d.device_id) ? 'rgba(255,100,0,0.07)' : (hovered === d.device_id ? 'var(--row-hover)' : 'transparent'), cursor: 'pointer' }">
            <td :style="{ ...tdStyle, width: '32px', paddingRight: 0 }">
              <BaseCheckbox :checked="selected.has(d.device_id)" @click="toggleSel(d.device_id)"/>
            </td>
            <td class="az-flex" :style="tdStyle"><span style="color:var(--fg);font-weight:500">{{ d.name }}</span></td>
            <td :style="{ ...tdStyle, fontFamily: '\'JetBrains Mono\', monospace', fontSize: '11px', color: 'var(--fg-muted)' }">{{ d.short_id }}</td>
            <td :style="tdStyle">
              <span :style="{ display:'inline-flex', alignItems:'center', gap:'4px', fontSize:'11px', color: d.is_online ? 'var(--sem-success)' : 'var(--fg-disabled)', fontWeight: 600 }">
                <span :style="{ width:'6px', height:'6px', borderRadius:'50%', background: d.is_online ? 'var(--sem-success)' : 'var(--fg-disabled)' }"/>
                {{ d.is_online ? 'online' : 'offline' }}
                <span v-if="!d.is_active" style="margin-left:6px;color:var(--sem-warning)">· неакт.</span>
              </span>
            </td>
            <td :style="tdStyle">
              <template v-if="d.is_online">
                <span :style="{ display:'inline-flex', alignItems:'center', gap:'6px', color: batteryColor(d.battery), fontFamily:'\'JetBrains Mono\',monospace', fontSize:'12px' }">
                  <AppIcon v-if="d.is_charging" name="zap" :size="11" color="currentColor"/>
                  {{ d.battery }}%
                </span>
              </template>
              <span v-else style="color:var(--fg-disabled)">—</span>
            </td>
            <td :style="{ ...tdStyle, fontFamily: '\'JetBrains Mono\', monospace', fontSize: '12px', color: d.is_online && d.queue > 0 ? '#FF6400' : 'var(--fg-muted)' }">
              {{ d.is_online ? d.queue : '—' }}
            </td>
            <td v-if="isWeightedRR" :style="tdStyle">
              <span style="display:inline-flex;align-items:center;gap:5px">
                <AppIcon name="layers" :size="12" color="var(--fg-muted)"/>
                <span style="font-family:'JetBrains Mono',monospace;font-size:12px;color:var(--fg)">{{ weightOf(d) }}</span>
              </span>
            </td>
            <td :style="{ ...tdStyle, fontSize: '12px', color: 'var(--fg-muted)' }">{{ simListText(d) }}</td>
            <td :style="{ ...tdStyle, fontSize: '11px', color: 'var(--fg-muted)' }">{{ formatLastSeen(d.last_online_date, d.is_online) }}</td>
            <td :style="tdStyle">
              <div style="display:flex;gap:2px" :style="{ opacity: hovered === d.device_id ? 1 : 0, transition: 'opacity 80ms' }">
                <button @click.stop="toggleActive(d)" :title="d.is_active ? 'Деактивировать' : 'Активировать'" :style="actionBtnStyle">
                  <AppIcon :name="d.is_active ? 'pause' : 'play'" :size="12" color="currentColor"/>
                </button>
                <button @click.stop="confirmRemove(d)" title="Отвязать" :style="{ ...actionBtnStyle, color: 'var(--sem-error)' }">
                  <AppIcon name="unlink" :size="12" color="currentColor"/>
                </button>
              </div>
            </td>
          </tr>
        </TransitionGroup>
      </table>
    </div>

    <!-- пока что-то выделено, на месте пагинации — действия над выделенным -->
    <Pagination v-if="!selected.size" :page="safePage" :total-pages="totalPages" :total="filtered.length" :page-size="fit.count" @page="page = $event"/>
    <BulkBar
      :count="selected.size"
      :total="filtered.length"
      :actions="bulkActions"
      @select-all="selectAll"
      @clear="clearSel"
    />
    </div>

    <BindDeviceModal v-if="showModal" @close="showModal = false"/>

    <JbConfirm
      :open="!!pendingDelete"
      title="Отвязать устройство?"
      :body="`Устройство «${pendingDelete?.name}» будет отвязано и отключено от шлюза.`"
      confirm-label="Отвязать"
      destructive
      @cancel="pendingDelete = null"
      @confirm="doDelete"
    />
  </div>
</template>

<script setup>
import { ref, computed, watch, onMounted, reactive } from 'vue'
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

const store = useDevicesStore()
const router = useRouter()
const showModal = ref(false)

const balancerStrategy = ref(localStorage.getItem('balancer.strategy') || 'random')
const balancerWeights  = ref({})
const isWeightedRR = computed(() => balancerStrategy.value === 'weighted_rr')
function weightOf(device) {
  return balancerWeights.value[device.device_id] ?? 1
}
const filter = ref('all')
const q = ref('')
const hovered = ref(null)
const pendingDelete = ref(null)

function onRowClick(d) {
  if (selected.value.size > 0) { toggleSel(d.device_id); return }
  router.push(`/devices/${d.device_id}`)
}

const bulkActions = computed(() => [
  { label: 'Отключить', icon: 'ban', danger: true, onClick: async () => {
    const ids = [...selected.value]
    for (const id of ids) {
      try { await store.updateDevice(id, { is_active: false }) } catch {}
    }
    emitToast({ text: `Отключено ${ids.length}` })
    clearSel()
  }},
  { label: 'Отвязать', icon: 'unlink', danger: true, onClick: async () => {
    const ids = [...selected.value]
    for (const id of ids) {
      try { await store.removeDevice(id) } catch {}
    }
    emitToast({ text: `Отвязано ${ids.length}` })
    clearSel()
  }},
])

const tabs = computed(() => [
  { id: 'all',      label: 'Все',          count: store.devices.length },
  { id: 'online',   label: 'Online',       count: store.devices.filter(d => d.is_online).length },
  { id: 'offline',  label: 'Offline',      count: store.devices.filter(d => !d.is_online).length },
  { id: 'active',   label: 'Активные',     count: store.devices.filter(d => d.is_active).length },
  { id: 'inactive', label: 'Неактивные',   count: store.devices.filter(d => !d.is_active).length },
])

const filtered = computed(() => {
  let rows = store.devices
  if (filter.value === 'online')   rows = rows.filter(d => d.is_online)
  if (filter.value === 'offline')  rows = rows.filter(d => !d.is_online)
  if (filter.value === 'active')   rows = rows.filter(d => d.is_active)
  if (filter.value === 'inactive') rows = rows.filter(d => !d.is_active)
  if (q.value) {
    const s = q.value.toLowerCase()
    rows = rows.filter(d => (d.name + ' ' + (d.short_id || '')).toLowerCase().includes(s))
  }
  return rows
})
const { selected, toggleSel, selectAll, clearSel } = useSelection(() => filtered.value.map(d => d.device_id))

const tableWrap = ref(null)
const fit = useFitRows(tableWrap)
const page = ref(1)
const totalPages = computed(() => Math.max(1, Math.ceil(filtered.value.length / fit.count)))
const safePage = computed(() => Math.min(page.value, totalPages.value))
const pageRows = computed(() => filtered.value.slice((safePage.value - 1) * fit.count, safePage.value * fit.count))
const rowMotion = useRowMotion(() => pageRows.value.map(d => d.device_id))
watch([q, filter], () => { page.value = 1 })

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
    .map(s => [s.operator || `Слот ${s.slot}`, s.phone_number].filter(Boolean).join(' '))
    .join(' · ') || '—'
}

function formatLastSeen(ts, isOnline) {
  if (isOnline) return 'Сейчас'
  if (!ts) return 'Никогда'
  const d = new Date(ts * 1000)
  const p = (n) => String(n).padStart(2, '0')
  return `${p(d.getDate())}.${p(d.getMonth() + 1)}.${d.getFullYear()} ${p(d.getHours())}:${p(d.getMinutes())}`
}

async function toggleActive(d) {
  try {
    await store.updateDevice(d.device_id, { is_active: !d.is_active })
    emitToast({ text: `Device ${!d.is_active ? 'activated' : 'deactivated'}` })
  } catch {
    emitToast({ text: 'Failed to update device', kind: 'error' })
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
    emitToast({ text: `Устройство «${name}» отвязано` })
  } catch {
    emitToast({ text: 'Не удалось отвязать', kind: 'error' })
  }
  pendingDelete.value = null
}

async function refresh() {
  await store.fetchDevices()
  emitToast(store.error ? { text: 'Не удалось обновить список', kind: 'error' } : { text: 'Список обновлён' })
}

onMounted(() => {
  store.fetchDevices()
  try { balancerWeights.value = JSON.parse(localStorage.getItem('balancer.weights') || '{}') } catch {}

})
</script>
