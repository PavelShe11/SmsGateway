<template>
  <div style="flex:1;display:flex;flex-direction:column;background:#191919;color:#FFFFFF;min-height:0">

    <!-- Header -->
    <div style="padding:10px 16px;display:flex;align-items:center;justify-content:space-between;border-bottom:1px solid #242424">
      <div style="font-size:11px;font-weight:700;color:#666666;text-transform:uppercase;letter-spacing:0.06em">устройства</div>
      <BaseButton variant="primary" icon="plus" @click="showModal = true">Подключить</BaseButton>
    </div>

    <!-- Toolbar -->
    <div class="az-filter-row" style="padding:8px 16px;border-bottom:1px solid #242424;display:flex;gap:8px;align-items:center">
      <BaseInput v-model="q" icon="search" placeholder="Поиск по имени или ID..." :style="{ width: '280px' }"/>
      <span class="hide-mobile" style="flex:1"/>
      <AutoRefreshControl v-if="degraded" storageKey="devices" @refresh="store.fetchDevices()"/>
      <BaseButton variant="secondary" icon="refresh" @click="store.fetchDevices()">Обновить</BaseButton>
    </div>

    <TabStrip v-model="filter" :tabs="tabs"/>

    <!-- Table -->
    <div style="flex:1;min-height:0;overflow:auto;background:#161616">
      <EmptyState v-if="filtered.length === 0"
        text="// устройств не найдено"
        hint="Попробуйте другой фильтр или подключите новое устройство."/>
      <table v-else style="min-width:100%;border-collapse:collapse;font-family:inherit;font-size:12px">
        <thead>
          <tr style="background:#141414;position:sticky;top:0;z-index:1">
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
            <th :style="thStyle">LAST SEEN</th>
            <th :style="thStyle"/>
          </tr>
        </thead>
        <tbody>
          <tr v-if="store.loading && !store.devices.length">
            <td colspan="10" style="padding:24px;text-align:center;color:#666666;font-family:'JetBrains Mono',monospace">// загрузка...</td>
          </tr>
          <tr v-for="d in filtered" :key="d.device_id"
            @click="onRowClick(d)"
            @mouseenter="hovered = d.device_id" @mouseleave="hovered = null"
            :style="{ background: selected.has(d.device_id) ? 'rgba(255,100,0,0.07)' : (hovered === d.device_id ? '#242424' : 'transparent'), cursor: 'pointer' }">
            <td :style="{ ...tdStyle, width: '32px', paddingRight: 0 }">
              <BaseCheckbox :checked="selected.has(d.device_id)" @click="toggleSel(d.device_id)"/>
            </td>
            <td :style="tdStyle"><span style="color:#FFFFFF;font-weight:500">{{ d.name }}</span></td>
            <td :style="{ ...tdStyle, fontFamily: '\'JetBrains Mono\', monospace', fontSize: '11px', color: '#666666' }">{{ d.short_id }}</td>
            <td :style="tdStyle">
              <span :style="{ display:'inline-flex', alignItems:'center', gap:'4px', fontSize:'11px', color: d.is_online ? '#3ECF6A' : '#3A3A3A', fontWeight: 600 }">
                <span :style="{ width:'6px', height:'6px', borderRadius:'50%', background: d.is_online ? '#3ECF6A' : '#3A3A3A' }"/>
                {{ d.is_online ? 'online' : 'offline' }}
                <span v-if="!d.is_active" style="margin-left:6px;color:#F59E0B">· неакт.</span>
              </span>
            </td>
            <td :style="tdStyle">
              <template v-if="d.is_online">
                <span :style="{ display:'inline-flex', alignItems:'center', gap:'6px', color: batteryColor(d.battery), fontFamily:'\'JetBrains Mono\',monospace', fontSize:'12px' }">
                  <AppIcon v-if="d.is_charging" name="zap" :size="11" color="currentColor"/>
                  {{ d.battery }}%
                </span>
              </template>
              <span v-else style="color:#3A3A3A">—</span>
            </td>
            <td :style="{ ...tdStyle, fontFamily: '\'JetBrains Mono\', monospace', fontSize: '12px', color: d.is_online && d.queue > 0 ? '#FF6400' : '#666666' }">
              {{ d.is_online ? d.queue : '—' }}
            </td>
            <td v-if="isWeightedRR" :style="tdStyle">
              <span style="display:inline-flex;align-items:center;gap:5px">
                <AppIcon name="layers" :size="12" color="#666666"/>
                <span style="font-family:'JetBrains Mono',monospace;font-size:12px;color:#FFFFFF">{{ weightOf(d) }}</span>
              </span>
            </td>
            <td :style="{ ...tdStyle, fontSize: '12px', color: '#666666' }">{{ simListText(d) }}</td>
            <td :style="{ ...tdStyle, fontSize: '11px', color: '#666666' }">{{ formatLastSeen(d.last_online_date, d.is_online) }}</td>
            <td :style="tdStyle">
              <div style="display:flex;gap:2px" :style="{ opacity: hovered === d.device_id ? 1 : 0, transition: 'opacity 80ms' }">
                <button @click.stop="toggleActive(d)" :title="d.is_active ? 'Деактивировать' : 'Активировать'" :style="actionBtnStyle">
                  <AppIcon :name="d.is_active ? 'pause' : 'play'" :size="12" color="currentColor"/>
                </button>
                <button @click.stop="confirmRemove(d)" title="Отвязать" :style="{ ...actionBtnStyle, color: '#E84040' }">
                  <AppIcon name="unlink" :size="12" color="currentColor"/>
                </button>
              </div>
            </td>
          </tr>
        </tbody>
      </table>
    </div>

    <BulkBar
      :count="selected.size"
      :total="filtered.length"
      :actions="bulkActions"
      @select-all="selectAll"
      @clear="clearSel"
    />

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
import { ref, computed, onMounted, onUnmounted, reactive } from 'vue'
import { useRouter } from 'vue-router'
import { useDevicesStore } from '../stores/devices'
import { useServerEvents } from '../composables/useServerEvents'
import BindDeviceModal from '../components/devices/BindDeviceModal.vue'
import BaseButton from '../components/ui/BaseButton.vue'
import BaseInput from '../components/ui/BaseInput.vue'
import BaseCheckbox from '../components/ui/BaseCheckbox.vue'
import BulkBar from '../components/ui/BulkBar.vue'
import TabStrip from '../components/ui/TabStrip.vue'
import EmptyState from '../components/ui/EmptyState.vue'
import JbConfirm from '../components/ui/JbConfirm.vue'
import AppIcon from '../components/ui/AppIcon.vue'
import AutoRefreshControl from '../components/ui/AutoRefreshControl.vue'
import { emitToast } from '../composables/useToast'

const store = useDevicesStore()
const router = useRouter()
const showModal = ref(false)
const { on, degraded } = useServerEvents()
let unsubscribe = []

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
const selected = ref(new Set())

function toggleSel(id) {
  const next = new Set(selected.value)
  if (next.has(id)) next.delete(id)
  else next.add(id)
  selected.value = next
}
function selectAll() {
  selected.value = new Set(filtered.value.map(d => d.device_id))
}
function clearSel() {
  selected.value = new Set()
}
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

function stripColor(d) {
  if (!d.is_online) return '#3A3A3A'
  if (!d.is_active) return '#F59E0B'
  return '#3ECF6A'
}

function batteryColor(b) {
  if (b == null) return '#666666'
  if (b <= 20) return '#E84040'
  if (b <= 40) return '#F59E0B'
  return '#3ECF6A'
}

function simListText(d) {
  return (d.sim_list || [])
    .map(s => [s.operator || `Слот ${s.slot}`, s.phone_number].filter(Boolean).join(' '))
    .join(' · ') || '—'
}

function formatLastSeen(ts, isOnline) {
  if (isOnline) return 'now'
  if (!ts) return 'never'
  const date = new Date(ts * 1000)
  const day = date.getDate()
  const month = date.toLocaleString('en', { month: 'short' })
  const year = date.getFullYear()
  const hh = String(date.getHours()).padStart(2, '0')
  const mm = String(date.getMinutes()).padStart(2, '0')
  return `${day} ${month} ${year}, ${hh}:${mm}`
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

onMounted(() => {
  store.fetchDevices()
  try { balancerWeights.value = JSON.parse(localStorage.getItem('balancer.weights') || '{}') } catch {}

  unsubscribe.push(on('device', () => store.fetchDevices()))
})

onUnmounted(() => {
  unsubscribe.forEach(off => off())
  unsubscribe = []
})
</script>
