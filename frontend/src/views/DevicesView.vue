<template>
  <div style="flex:1;display:flex;flex-direction:column;background:#0F172A;color:#DCDCDC;min-height:0">

    <!-- Header -->
    <div style="padding:10px 16px;display:flex;align-items:center;justify-content:space-between;border-bottom:1px solid #2B313A">
      <div style="font-size:11px;font-weight:700;color:#8A9199;text-transform:uppercase;letter-spacing:0.06em">// devices</div>
      <BaseButton variant="primary" icon="plus" @click="showModal = true">Connect device</BaseButton>
    </div>

    <TabStrip v-model="filter" :tabs="tabs"/>

    <!-- Toolbar -->
    <div style="padding:8px 16px;border-bottom:1px solid #2B313A;display:flex;gap:8px;align-items:center">
      <BaseInput v-model="q" icon="search" placeholder="Search by name or ID..." :style="{ width: '280px' }"/>
      <span style="flex:1"/>
      <AutoRefreshControl storageKey="devices" @refresh="store.fetchDevices()"/>
      <BaseButton variant="secondary" icon="refresh" @click="store.fetchDevices()">Refresh</BaseButton>
    </div>

    <!-- Table -->
    <div style="flex:1;overflow:auto;background:#1B1F24">
      <EmptyState v-if="filtered.length === 0"
        text="// no devices match"
        hint="Try a different filter, or connect a new device."/>
      <table v-else style="width:100%;border-collapse:collapse;font-family:inherit;font-size:12px">
        <thead>
          <tr style="background:#161A1F;position:sticky;top:0;z-index:1">
            <th style="width:6px"/>
            <th :style="thStyle">NAME</th>
            <th :style="thStyle">ID</th>
            <th :style="thStyle">STATE</th>
            <th :style="thStyle">BATTERY</th>
            <th :style="thStyle">QUEUE</th>
            <th :style="thStyle">SIMS</th>
            <th :style="thStyle">AGENT</th>
            <th :style="thStyle">ANDROID</th>
            <th :style="thStyle">DELAY</th>
            <th :style="thStyle">LAST SEEN</th>
            <th :style="thStyle"/>
          </tr>
        </thead>
        <tbody>
          <tr v-if="store.loading && !store.devices.length">
            <td colspan="12" style="padding:24px;text-align:center;color:#8A9199;font-family:'JetBrains Mono',monospace">// loading...</td>
          </tr>
          <tr v-for="d in filtered" :key="d.device_id"
            @click="$router.push(`/devices/${d.device_id}`)"
            @mouseenter="hovered = d.device_id" @mouseleave="hovered = null"
            :style="{ background: hovered === d.device_id ? '#2A2F36' : 'transparent', cursor: 'pointer' }">
            <td :style="{ padding: 0, width: '6px', background: stripColor(d) }"/>
            <td :style="tdStyle"><span style="color:#DCDCDC;font-weight:500">{{ d.name }}</span></td>
            <td :style="{ ...tdStyle, fontFamily: '\'JetBrains Mono\', monospace', fontSize: '11px', color: '#8A9199' }">{{ d.short_id }}</td>
            <td :style="tdStyle">
              <span :style="{ display:'inline-flex', alignItems:'center', gap:'4px', fontSize:'11px', color: d.is_online ? '#6A8759' : '#5C6370', fontWeight: 600 }">
                <span :style="{ width:'6px', height:'6px', borderRadius:'50%', background: d.is_online ? '#6A8759' : '#5C6370' }"/>
                {{ d.is_online ? 'online' : 'offline' }}
                <span v-if="!d.is_active" style="margin-left:6px;color:#CC7832">· inactive</span>
              </span>
            </td>
            <td :style="tdStyle">
              <template v-if="d.is_online">
                <span :style="{ display:'inline-flex', alignItems:'center', gap:'6px', color: batteryColor(d.battery), fontFamily:'\'JetBrains Mono\',monospace', fontSize:'12px' }">
                  <AppIcon v-if="d.is_charging" name="zap" :size="11" color="currentColor"/>
                  {{ d.battery }}%
                </span>
              </template>
              <span v-else style="color:#5C6370">—</span>
            </td>
            <td :style="{ ...tdStyle, fontFamily: '\'JetBrains Mono\', monospace', fontSize: '12px', color: d.is_online && d.queue > 0 ? '#38BDF8' : '#8A9199' }">
              {{ d.is_online ? d.queue : '—' }}
            </td>
            <td :style="{ ...tdStyle, fontSize: '12px', color: '#8A9199', fontFamily: '\'JetBrains Mono\', monospace' }">{{ d.is_online ? (d.sim_list || []).length : '—' }}</td>
            <td :style="{ ...tdStyle, fontFamily: '\'JetBrains Mono\', monospace', fontSize: '11px', color: '#8A9199' }">
              {{ d.agent_version || '—' }}
            </td>
            <td :style="{ ...tdStyle, fontSize: '11px', color: '#8A9199' }">
              {{ d.android_version || '—' }}
            </td>
            <td :style="{ ...tdStyle, fontFamily: '\'JetBrains Mono\', monospace', fontSize: '12px', color: '#8A9199' }">{{ d.sms_delay }}s</td>
            <td :style="{ ...tdStyle, fontSize: '11px', color: '#8A9199' }">{{ formatLastSeen(d.last_online_date, d.is_online) }}</td>
            <td :style="tdStyle">
              <div style="display:flex;gap:2px" :style="{ opacity: hovered === d.device_id ? 1 : 0, transition: 'opacity 80ms' }">
                <button @click.stop="toggleActive(d)" :title="d.is_active ? 'Deactivate' : 'Activate'" :style="actionBtnStyle">
                  <AppIcon :name="d.is_active ? 'pause' : 'play'" :size="12" color="currentColor"/>
                </button>
                <button @click.stop="confirmRemove(d)" title="Delete" :style="{ ...actionBtnStyle, color: '#FF6B68' }">
                  <AppIcon name="trash" :size="12" color="currentColor"/>
                </button>
              </div>
            </td>
          </tr>
        </tbody>
      </table>
    </div>

    <BindDeviceModal v-if="showModal" @close="showModal = false"/>

    <JbConfirm
      :open="!!pendingDelete"
      title="Delete device?"
      :body="`Device «${pendingDelete?.name}» will be removed and disconnected from the gateway.`"
      confirm-label="Delete"
      destructive
      @cancel="pendingDelete = null"
      @confirm="doDelete"
    />
  </div>
</template>

<script setup>
import { ref, computed, onMounted } from 'vue'
import { useDevicesStore } from '../stores/devices'
import BindDeviceModal from '../components/devices/BindDeviceModal.vue'
import BaseButton from '../components/ui/BaseButton.vue'
import BaseInput from '../components/ui/BaseInput.vue'
import TabStrip from '../components/ui/TabStrip.vue'
import EmptyState from '../components/ui/EmptyState.vue'
import JbConfirm from '../components/ui/JbConfirm.vue'
import AppIcon from '../components/ui/AppIcon.vue'
import AutoRefreshControl from '../components/ui/AutoRefreshControl.vue'
import { emitToast } from '../composables/useToast'

const store = useDevicesStore()
const showModal = ref(false)
const filter = ref('all')
const q = ref('')
const hovered = ref(null)
const pendingDelete = ref(null)

const tabs = computed(() => [
  { id: 'all',      label: 'All',      count: store.devices.length },
  { id: 'online',   label: 'Online',   count: store.devices.filter(d => d.is_online).length },
  { id: 'offline',  label: 'Offline',  count: store.devices.filter(d => !d.is_online).length },
  { id: 'active',   label: 'Active',   count: store.devices.filter(d => d.is_active).length },
  { id: 'inactive', label: 'Inactive', count: store.devices.filter(d => !d.is_active).length },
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

function stripColor(d) {
  if (!d.is_online) return '#5C6370'
  if (!d.is_active) return '#CC7832'
  return '#6A8759'
}

function batteryColor(b) {
  if (b == null) return '#8A9199'
  if (b <= 20) return '#FF6B68'
  if (b <= 40) return '#CC7832'
  return '#6A8759'
}

function simList(d) {
  return (d.sim_list || []).map(s => s.operator || `Slot ${s.slot}`).join(' · ') || '—'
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
    emitToast({ text: `Device «${name}» deleted` })
  } catch {
    emitToast({ text: 'Failed to delete', kind: 'error' })
  }
  pendingDelete.value = null
}

onMounted(() => store.fetchDevices())
</script>
