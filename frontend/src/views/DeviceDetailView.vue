<template>
  <div style="flex:1;display:flex;flex-direction:column;background:#0F172A;color:#DCDCDC;min-height:0">

    <!-- Breadcrumb header -->
    <div style="padding:10px 16px;border-bottom:1px solid #2B313A;display:flex;align-items:center;gap:8px">
      <button @click="$router.push('/devices')" style="background:transparent;border:none;color:#8A9199;cursor:pointer;display:inline-flex;align-items:center;gap:4px;font-size:12px;padding:0">
        <AppIcon name="chevronLeft" :size="14" color="currentColor"/> Devices
      </button>
      <span style="color:#5C6370">/</span>
      <span style="font-size:13px;font-weight:600;color:#DCDCDC">{{ d?.name || '...' }}</span>
      <span v-if="d?.short_id" style="font-family:'JetBrains Mono',monospace;font-size:11px;color:#8A9199;margin-left:4px">#{{ d.short_id }}</span>
      <span style="flex:1"/>
      <AutoRefreshControl storageKey="device-detail" @refresh="load()"/>
      <span v-if="d" :style="{
        display:'inline-flex',alignItems:'center',gap:'4px',fontSize:'11px',
        color: d.is_online ? '#6A8759' : '#5C6370',fontWeight:600
      }">
        <span :style="{ width:'6px',height:'6px',borderRadius:'50%',background: d.is_online ? '#6A8759' : '#5C6370' }"/>
        {{ d.is_online ? 'online' : 'offline' }}
      </span>
    </div>

    <div v-if="!d" style="flex:1;padding:24px;font-family:'JetBrains Mono',monospace;color:#8A9199">
      // loading...
    </div>

    <div v-else style="flex:1;overflow:auto;padding:16px;display:flex;flex-direction:column;gap:16px">

      <!-- KPI strip -->
      <div style="display:grid;grid-template-columns:repeat(4,1fr);gap:8px">
        <KpiTile
          label="Battery"
          :value="d.is_online ? `${d.battery}%` : '—'"
          :sub="d.is_online ? (d.is_charging ? 'charging' : 'on battery') : 'offline'"
          :gutter="d.is_online ? batteryGutter : '#5C6370'"
          icon="battery"
        >
          <template v-if="d.is_online && d.is_charging" #value>
            <span style="display:inline-flex;align-items:center;gap:8px">
              {{ d.battery }}%
              <AppIcon name="zap" :size="18" :color="batteryGutter"/>
            </span>
          </template>
        </KpiTile>
        <KpiTile
          label="Queue"
          :value="d.is_online ? d.queue : '—'"
          :sub="d.is_online ? (d.queue > 0 ? 'pending' : 'idle') : 'offline'"
          :gutter="d.is_online && d.queue > 0 ? '#38BDF8' : '#5C6370'"
          icon="layers"
        />
        <KpiTile
          label="SIMs"
          :value="(d.sim_list || []).length || '—'"
          :sub="(d.sim_list || []).length ? ((d.sim_list || []).map(s => s.operator).filter(Boolean).join(' · ') || '—') : 'offline'"
          :gutter="d.is_online ? '#6897BB' : '#5C6370'"
          icon="smartphone"
        />
        <KpiTile
          label="Delay"
          :value="`${d.sms_delay}s`"
          sub="between sends"
          gutter="#5C6370"
          icon="clock"
        />
      </div>

      <!-- Settings + SIM cards -->
      <div style="display:grid;grid-template-columns:1fr 1fr;gap:12px">
        <BaseCard :padding="12">
          <SectionHead>// settings</SectionHead>

          <div :style="settingRowStyle">
            <div style="flex:1">
              <div style="font-size:13px;font-weight:500;color:#DCDCDC">Active</div>
              <div style="font-size:11px;color:#8A9199;margin-top:2px">Disable to stop sending from this device.</div>
            </div>
            <BaseToggle :modelValue="d.is_active" :disabled="saving" @update:modelValue="setActive"/>
          </div>

          <div :style="settingRowStyle">
            <div style="flex:1">
              <div style="font-size:13px;font-weight:500;color:#DCDCDC">Send delay (s)</div>
              <div style="font-size:11px;color:#8A9199;margin-top:2px">Pause between consecutive messages.</div>
            </div>
            <BaseInput :modelValue="String(d.sms_delay)" mono :style="{ width: '80px' }" @update:modelValue="onDelayInput" @enter="commitDelay"/>
          </div>

          <div :style="settingRowStyle">
            <div style="flex:1">
              <div style="font-size:13px;font-weight:500;color:#DCDCDC">Default SIM</div>
              <div style="font-size:11px;color:#8A9199;margin-top:2px">Used when message has no SIM specified.</div>
            </div>
            <BaseSelect :modelValue="String(d.to_sim)" :options="simOptions" @update:modelValue="setDefaultSim"/>
          </div>

          <div style="display:flex;gap:6px;margin-top:10px;justify-content:flex-end;border-top:1px solid #2B313A;padding-top:10px">
            <BaseButton variant="secondary" icon="rotateCcw" :disabled="!d.is_online || restarting" @click="confirmRestart = true">Restart agent</BaseButton>
            <BaseButton variant="destructive" icon="trash" @click="confirmDelete = true">Remove device</BaseButton>
          </div>
        </BaseCard>

        <BaseCard :padding="12">
          <SectionHead>
            // SIM cards
            <template v-if="!d.is_online && (d.sim_list || []).length" #right>
              <span style="font-size:10px;color:#5C6370;font-family:'JetBrains Mono',monospace">last known</span>
            </template>
          </SectionHead>
          <div :style="{ display:'flex', flexDirection:'column', gap:'8px', opacity: d.is_online ? 1 : 0.5 }">
            <div v-for="s in (d.sim_list || [])" :key="s.slot"
              style="display:flex;align-items:center;gap:10px;padding:10px;background:#1B1F24;border-radius:4px;border:1px solid #2B313A">
              <div style="width:32px;height:32px;border-radius:4px;background:#1E293B;border:1px solid #3C4250;display:flex;align-items:center;justify-content:center;font-family:'JetBrains Mono',monospace;font-size:14px;font-weight:600;color:#38BDF8">
                {{ s.slot }}
              </div>
              <div style="flex:1">
                <div style="font-size:13px;font-weight:500;color:#DCDCDC">Slot {{ s.slot }}</div>
                <div style="font-size:11px;color:#8A9199">{{ s.operator || '—' }}</div>
              </div>
            </div>
            <div v-if="!(d.sim_list || []).length" style="font-size:12px;color:#8A9199;padding:8px;font-family:'JetBrains Mono',monospace">// no SIMs detected</div>
          </div>
        </BaseCard>
      </div>

      <!-- Recent activity -->
      <BaseCard :padding="12">
        <SectionHead>
          // recent activity
          <template #right>
            <BaseButton variant="ghost" size="sm" iconRight="arrowRight" @click="$router.push('/sms')">All messages</BaseButton>
          </template>
        </SectionHead>

        <table v-if="recentSms.length" style="width:100%;border-collapse:collapse;font-family:inherit;font-size:12px">
          <thead>
            <tr>
              <th :style="thStyle">TIME</th>
              <th :style="thStyle">STATUS</th>
              <th :style="thStyle">PHONE</th>
              <th :style="thStyle">TEXT</th>
              <th :style="thStyle">SIM</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="r in recentSms" :key="r.id">
              <td :style="{ ...tdStyle, fontFamily: '\'JetBrains Mono\', monospace', fontSize: '11px', color: '#8A9199' }">{{ formatTime(r.created_at) }}</td>
              <td :style="tdStyle">
                <span v-if="STATUS_META[r.status]" :style="{ display: 'inline-flex', alignItems: 'center', gap: '4px', color: STATUS_META[r.status].color, fontSize: '11px', fontWeight: 600 }">
                  <AppIcon :name="STATUS_META[r.status].icon" :size="11" color="currentColor"/>
                  {{ STATUS_META[r.status].label }}
                </span>
              </td>
              <td :style="{ ...tdStyle, fontFamily: '\'JetBrains Mono\', monospace', fontSize: '11px' }">{{ r.phone_number }}</td>
              <td :style="{ ...tdStyle, color: '#8A9199', maxWidth: '360px', overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap' }">{{ r.message }}</td>
              <td :style="{ ...tdStyle, fontFamily: '\'JetBrains Mono\', monospace', fontSize: '11px', color: '#8A9199' }">{{ r.sim_took_id || r.sim_id || '—' }}</td>
            </tr>
          </tbody>
        </table>
        <div v-else style="font-size:12px;color:#8A9199;padding:8px 4px;font-family:'JetBrains Mono',monospace">// no messages yet</div>
      </BaseCard>
    </div>

    <JbConfirm
      :open="confirmDelete"
      title="Delete device?"
      :body="`Device «${d?.name}» will be removed and disconnected from the gateway.`"
      confirm-label="Delete"
      destructive
      @cancel="confirmDelete = false"
      @confirm="doDelete"
    />

    <JbConfirm
      :open="confirmRestart"
      title="Restart agent?"
      body="The device will briefly disconnect from the gateway and active SMS will return to the queue."
      confirm-label="Restart"
      @cancel="confirmRestart = false"
      @confirm="doRestart"
    />
  </div>
</template>

<script setup>
import { ref, computed, onMounted, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useDevicesStore } from '../stores/devices'
import { useSmsStore } from '../stores/sms'
import { getDevice, restartDevice } from '../api/devices'
import { STATUS_META } from '../tokens'
import KpiTile from '../components/ui/KpiTile.vue'
import SectionHead from '../components/ui/SectionHead.vue'
import BaseCard from '../components/ui/BaseCard.vue'
import BaseButton from '../components/ui/BaseButton.vue'
import BaseInput from '../components/ui/BaseInput.vue'
import BaseSelect from '../components/ui/BaseSelect.vue'
import BaseToggle from '../components/ui/BaseToggle.vue'
import JbConfirm from '../components/ui/JbConfirm.vue'
import AppIcon from '../components/ui/AppIcon.vue'
import AutoRefreshControl from '../components/ui/AutoRefreshControl.vue'
import { emitToast } from '../composables/useToast'

const route = useRoute()
const router = useRouter()
const store = useDevicesStore()
const smsStore = useSmsStore()

const d = ref(null)
const saving = ref(false)
const restarting = ref(false)
const confirmDelete = ref(false)
const confirmRestart = ref(false)
const delayDraft = ref(null)

const deviceId = computed(() => route.params.id)

async function load() {
  try {
    d.value = await getDevice(deviceId.value)
  } catch (e) {
    router.push('/devices')
  }
}

const simOptions = computed(() => {
  const sims = (d.value?.sim_list || []).map(s => ({
    value: String(s.slot),
    label: `Slot ${s.slot}${s.operator ? ` · ${s.operator}` : ''}`,
  }))
  return [
    { value: '-2', label: 'Any SIM (default)' },
    ...sims,
  ]
})

const batteryGutter = computed(() => {
  const b = d.value?.battery
  if (b == null) return '#5C6370'
  if (b <= 20) return '#FF6B68'
  if (b <= 40) return '#CC7832'
  return '#6A8759'
})

const recentSms = computed(() =>
  smsStore.smsList.filter(r => r.device_id === deviceId.value || r.device_took_id === deviceId.value).slice(0, 10)
)

const settingRowStyle = {
  display: 'flex',
  alignItems: 'flex-start',
  gap: '12px',
  padding: '10px 0',
  borderTop: '1px solid #2B313A',
}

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

function formatTime(ts) {
  if (!ts) return '—'
  const date = new Date(typeof ts === 'number' ? ts * 1000 : ts)
  return date.toLocaleTimeString('ru-RU', { hour: '2-digit', minute: '2-digit', second: '2-digit' })
}

async function setActive(val) {
  saving.value = true
  try {
    await store.updateDevice(deviceId.value, { is_active: val })
    if (d.value) d.value.is_active = val
    emitToast({ text: `Device ${val ? 'activated' : 'deactivated'}` })
  } catch {
    emitToast({ text: 'Failed to update', kind: 'error' })
  } finally {
    saving.value = false
  }
}

async function setDefaultSim(val) {
  const num = parseInt(val, 10)
  saving.value = true
  try {
    await store.updateDevice(deviceId.value, { to_sim: num })
    if (d.value) d.value.to_sim = num
    emitToast({ text: 'Default SIM updated' })
  } catch {
    emitToast({ text: 'Failed to update', kind: 'error' })
  } finally {
    saving.value = false
  }
}

function onDelayInput(val) {
  delayDraft.value = parseInt(val, 10) || 0
  if (d.value) d.value.sms_delay = delayDraft.value
}

async function commitDelay() {
  if (delayDraft.value == null || delayDraft.value < 0) return
  saving.value = true
  try {
    await store.updateDevice(deviceId.value, { sms_delay: delayDraft.value })
    emitToast({ text: 'Send delay updated' })
  } catch {
    emitToast({ text: 'Failed to update', kind: 'error' })
  } finally {
    saving.value = false
  }
}

async function doRestart() {
  confirmRestart.value = false
  if (!d.value?.is_online) return
  restarting.value = true
  try {
    await restartDevice(deviceId.value)
    emitToast({ text: 'Restart command sent' })
  } catch {
    emitToast({ text: 'Failed to restart', kind: 'error' })
  } finally {
    restarting.value = false
  }
}

async function doDelete() {
  const name = d.value?.name
  try {
    await store.removeDevice(deviceId.value)
    emitToast({ text: `Device «${name}» deleted` })
    router.push('/devices')
  } catch {
    emitToast({ text: 'Failed to delete', kind: 'error' })
  }
  confirmDelete.value = false
}

watch(deviceId, load)

onMounted(() => {
  load()
  if (!smsStore.smsList.length) smsStore.fetchSms()
})
</script>
