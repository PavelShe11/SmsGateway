<template>
  <div style="flex:1;display:flex;flex-direction:column;background:var(--bg-page);color:var(--fg);min-height:0">

    <Teleport defer to="#az-topbar-title">
      <input v-if="nameEditing" ref="nameInputEl" v-model="nameDraft" maxlength="255"
        style="width:100%;height:28px;box-sizing:border-box;background:var(--bg-input);border:1px solid #FF6400;border-radius:6px;padding:0 8px;font-size:16px;font-weight:800;color:var(--fg);letter-spacing:-0.02em;outline:none;font-family:inherit"
        @blur="commitName" @keyup.enter="$event.target.blur()" @keyup.esc="cancelNameEdit"
      />
      <span v-else @click="startEditName" :title="uiText.devices.renameHint"
        style="display:block;font-size:16px;font-weight:800;color:var(--fg);letter-spacing:-0.02em;white-space:nowrap;overflow:hidden;text-overflow:ellipsis;cursor:pointer;border-radius:6px;padding:2px 4px;margin:-2px -4px;transition:background 80ms"
        @mouseenter="e=>e.currentTarget.style.background='var(--row-hover)'"
        @mouseleave="e=>e.currentTarget.style.background='transparent'"
      >{{ displayName }}</span>
    </Teleport>

    <Teleport defer to="#az-topbar-extra">
      <BaseButton class="device-refresh" variant="secondary" icon="refresh" hotkey="device.refresh" :aria-label="uiText.common.refresh" @click="refresh"><span class="device-refresh-label">{{ uiText.common.refresh }}</span></BaseButton>
    </Teleport>

    <div v-if="!d" class="az-page" style="flex:1;font-family:'JetBrains Mono',monospace;color:var(--fg-muted)">
      {{ uiText.common.loadingComment }}
    </div>

    <div v-else class="az-page" style="flex:1;min-height:0;overflow-y:auto;overflow-x:hidden;display:flex;flex-direction:column">

      <!-- KPI strip -->
      <div class="device-kpis">
        <KpiTile
          :label="uiText.devices.battery"
          :value="d.is_online ? uiText.common.percentage(d.battery) : uiText.common.unavailable"
          :sub="d.is_online ? (d.is_charging ? uiText.devices.charging : uiText.devices.onBattery) : uiText.common.offline"
          icon="battery"
        />
        <KpiTile
          :label="uiText.devices.queue"
          :value="d.is_online ? String(d.queue) : uiText.common.unavailable"
          :sub="d.is_online ? (d.queue > 0 ? uiText.devices.waiting : uiText.devices.idle) : uiText.common.offline"
          icon="layers"
        />
        <KpiTile
          class="hide-mobile"
          :label="uiText.devices.simCards"
          :value="String((d.sim_list || []).length || uiText.common.unavailable)"
          :sub="simSummary"
          icon="smartphone"
        />
      </div>

      <!-- Settings + SIM cards -->
      <div class="az-grid-2">
        <div style="background:var(--bg-card);border:1px solid var(--border-sub);border-radius:10px;padding:16px">
          <SectionHead>{{ uiText.common.settings }}</SectionHead>

          <div :style="settingRowStyle">
            <div style="flex:1 1 160px">
              <div style="font-size:13px;font-weight:600;color:var(--fg)">{{ uiText.devices.enabled }}</div>
              <div style="font-size:12px;color:var(--fg-muted);margin-top:2px">{{ uiText.devices.enabledHint }}</div>
            </div>
            <BaseToggle :modelValue="d.is_active" :disabled="saving" @update:modelValue="setActive"/>
          </div>

          <div :style="settingRowStyle">
            <div style="flex:1 1 160px">
              <div style="font-size:13px;font-weight:600;color:var(--fg)">{{ uiText.devices.queueCapacity }}</div>
              <div style="font-size:12px;color:var(--fg-muted);margin-top:2px">{{ uiText.devices.queueCapacityHint }}</div>
            </div>
            <div style="display:inline-flex;align-items:center;gap:6px;font-family:'JetBrains Mono',monospace;font-size:12px;color:var(--fg-muted);white-space:nowrap;flex-shrink:0">
              <span :title="d.backlog > 0 ? uiText.devices.backlogHint(d.queue, d.backlog) : null">{{ d.queue }}<template v-if="d.backlog > 0"> + <span style="color:#FF6400">{{ d.backlog }}</span></template> /</span>
              <BaseInput
                type="number"
                mono
                :min="1"
                :max="200"
                :model-value="String(queueCapacity)"
                :style="{ width: '60px' }"
                @update:modelValue="onQueueCapInput"
                @blur="commitQueueCap"
              />
            </div>
          </div>

          <div :style="settingRowStyle">
            <div style="flex:1 1 160px">
              <div style="font-size:13px;font-weight:600;color:var(--fg)">{{ uiText.devices.defaultSim }}</div>
              <div style="font-size:12px;color:var(--fg-muted);margin-top:2px">{{ uiText.devices.defaultSimHelp }}</div>
            </div>
            <BaseSelect :modelValue="d.default_sim_id || ''" :options="simOptions" @update:modelValue="setDefaultSim"/>
          </div>

          <div v-if="isWeighted" :style="settingRowStyle">
            <div style="flex:1 1 160px">
              <div style="font-size:13px;font-weight:600;color:var(--fg)">{{ uiText.devices.weight }}</div>
              <div style="font-size:12px;color:var(--fg-muted);margin-top:2px">{{ uiText.devices.weightHelp }}</div>
            </div>
            <div style="display:flex;align-items:center;gap:10px">
              <BaseInput
                type="number"
                mono
                :min="1"
                :max="100"
                :model-value="String(deviceWeight)"
                :style="{ width: '80px' }"
                @update:modelValue="onWeightInput"
                @blur="commitWeight"
              />
              <span style="font-family:'JetBrains Mono',monospace;font-size:12px;color:var(--fg-muted);white-space:nowrap">{{ trafficPct }}{{ uiText.devices.trafficPercent }}</span>
            </div>
          </div>

          <div v-if="isWeighted" style="margin-top:4px;padding:12px;background:var(--bg-editor);border:1px solid var(--border-sub);border-radius:8px">
            <div style="font-size:10px;font-weight:700;color:var(--fg-muted);text-transform:uppercase;letter-spacing:0.06em;margin-bottom:8px">{{ uiText.devices.trafficShare }}</div>
            <div style="display:flex;align-items:center;gap:10px">
              <div style="flex:1;height:4px;background:var(--row-hover);border-radius:2px;overflow:hidden">
                <div :style="{ height:'100%', width: trafficPct + '%', background: '#FF6400', borderRadius:'2px', transition:'width 150ms' }"/>
              </div>
              <span style="font-family:'JetBrains Mono',monospace;font-size:12px;font-weight:700;color:#FF6400;flex-shrink:0">{{ uiText.common.percentage(trafficPct) }}</span>
              <span style="font-size:12px;color:var(--fg-muted);flex-shrink:0;white-space:nowrap">{{ deviceWeight }} {{ uiText.common.of }} {{ totalWeight }} {{ uiText.common.sms }}</span>
            </div>
          </div>

          <div style="display:flex;gap:6px;margin-top:12px;justify-content:flex-end;border-top:1px solid var(--border-sub);padding-top:12px">
            <BaseButton data-test="reconnect" variant="secondary" icon="rotateCcw" hotkey="ctx.reconnect" :disabled="!d.is_online || reconnecting" @click="confirmReconnect = true">{{ uiText.devices.reconnect }}</BaseButton>
            <BaseButton variant="destructive" icon="unlink" hotkey="ctx.delete" @click="confirmDelete = true">{{ uiText.common.unbind }}</BaseButton>
          </div>
        </div>

        <div style="background:var(--bg-card);border:1px solid var(--border-sub);border-radius:10px;padding:16px">
          <SectionHead>
            {{ uiText.devices.simCards }}
            <template v-if="!d.is_online && (d.sim_list || []).length" #right>
              <span style="font-size:10px;color:var(--fg-disabled);font-family:'JetBrains Mono',monospace">{{ uiText.devices.latestData }}</span>
            </template>
          </SectionHead>
          <div :style="{ display:'flex', flexDirection:'column', gap:'8px', opacity: d.is_online ? 1 : 0.5 }">
            <div v-for="s in (d.sim_list || [])" :key="s.slot"
              :title="simTooltip(s)"
              style="display:flex;align-items:center;gap:10px;padding:10px;background:var(--bg-editor);border-radius:8px;border:1px solid var(--border-sub)">
              <div style="width:32px;height:32px;border-radius:8px;background:var(--bg-card);border:1px solid var(--border-str);display:flex;align-items:center;justify-content:center;font-family:'JetBrains Mono',monospace;font-size:14px;font-weight:700;color:#FF6400">
                {{ s.slot }}
              </div>
              <div style="flex:1">
                <div style="font-size:13px;font-weight:600;color:var(--fg)">{{ uiText.devices.slotHeader }} {{ s.slot }}</div>
                <div style="font-size:11px;color:var(--fg-muted)">{{ s.operator || uiText.common.unavailable }}</div>
                <div v-if="s.phone_number" style="font-size:11px;color:var(--fg-muted);font-family:'JetBrains Mono',monospace;margin-top:1px">{{ s.phone_number }}</div>
              </div>
              <span v-if="d.is_online" style="font-size:11px;color:var(--sem-success);font-weight:600">{{ uiText.devices.signalOk }}</span>
            </div>
            <div v-if="!(d.sim_list || []).length" style="font-size:12px;color:var(--fg-muted);padding:8px;font-family:'JetBrains Mono',monospace">{{ uiText.devices.noSim }}</div>
          </div>
        </div>
      </div>

      <!-- Recent activity -->
      <div :style="{ background: 'var(--bg-card)', border: '1px solid var(--border-sub)', borderRadius: '10px', padding: '16px', display: 'flex', flexDirection: 'column', flex: fillRecent ? '1 0 auto' : '0 0 auto' }">
        <SectionHead>
          {{ uiText.devices.recentMessages }}
          <template #right>
            <BaseButton variant="ghost" size="sm" iconRight="chevronRight" hotkey="ctx.open" @click="$router.push('/sms')">{{ uiText.common.all }}</BaseButton>
          </template>
        </SectionHead>

        <div ref="recentEl" class="az-noscroll-x" :style="{ overflowY: 'hidden', flex: fillRecent ? '1 1 0' : '0 0 auto', minHeight: fillRecent ? '420px' : '0' }">
        <table v-if="recentSms.length" :class="['az-fit', { 'az-full': fillRecent && fit.full(visibleSms.length) }]" :style="{ '--row-h': (fillRecent ? fit.rowH : ROW_MIN) + 'px' }" style="min-width:560px;width:100%;border-collapse:collapse;font-family:inherit;font-size:12px">
          <thead>
            <tr>
              <th :style="thStyle">{{ uiText.common.statusTimeHeader }}</th>
              <th :style="thStyle">{{ uiText.common.directionHeader }}</th>
              <th :style="thStyle">{{ uiText.common.statusHeader }}</th>
              <th :style="thStyle">{{ uiText.common.phoneHeader }}</th>
              <th :style="thStyle">{{ uiText.common.messageTextHeader }}</th>
              <th :style="thStyle">{{ uiText.common.sim }}</th>
            </tr>
          </thead>
          <TransitionGroup tag="tbody" v-bind="rowMotion">
            <tr v-for="r in visibleSms" :key="r.id" v-flash>
              <td :style="{ ...tdStyle, fontFamily: '\'JetBrains Mono\', monospace', fontSize: '11px', color: 'var(--fg-muted)' }">{{ formatTime(r.status_at) }}</td>
              <td :style="tdStyle">
                <AppIcon :name="r.direction === 'incoming' ? 'arrowDownLeft' : 'arrowUpRight'" :size="13"
                  :color="r.direction === 'incoming' ? 'var(--sem-info)' : 'var(--fg-muted)'"/>
              </td>
              <td :style="tdStyle">
                <span v-if="STATUS_META[r.status]" :style="{ display: 'inline-flex', alignItems: 'center', gap: '5px', color: STATUS_META[r.status].color, fontSize: '11px', fontWeight: 600 }">
                  <span :style="{ width: '6px', height: '6px', borderRadius: '50%', background: STATUS_META[r.status].color }"/>
                  {{ STATUS_META[r.status].label }}
                </span>
              </td>
              <td :style="{ ...tdStyle, fontFamily: '\'JetBrains Mono\', monospace', fontSize: '11px' }">{{ r.correspondent_phone_number }}</td>
              <td :style="{ ...tdStyle, color: 'var(--fg-muted)', maxWidth: '360px', overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap' }">{{ r.message }}</td>
              <td :style="{ ...tdStyle, fontFamily: '\'JetBrains Mono\', monospace', fontSize: '11px', color: 'var(--fg-muted)' }">{{ r.sim_took_slot != null ? uiText.common.slot(r.sim_took_slot) : uiText.common.unavailable }}</td>
            </tr>
          </TransitionGroup>
        </table>
        </div>
        <div v-if="!recentSms.length" style="font-size:13px;color:var(--fg-muted);padding:8px 4px">{{ uiText.devices.noMessages }}</div>
      </div>
    </div>

    <JbConfirm
      :open="confirmDelete"
      :title="uiText.common.unbindDeviceTitle"
      :body="uiText.common.unbindDeviceBody(d?.name)"
      :confirm-label="uiText.common.unbind"
      destructive
      @cancel="confirmDelete = false"
      @confirm="doDelete"
    />

    <JbConfirm
      data-test="reconnect-confirm"
      :open="confirmReconnect"
      :title="uiText.devices.reconnectTitle"
      :body="uiText.devices.reconnectBody"
      :confirm-label="uiText.devices.reconnect"
      @cancel="confirmReconnect = false"
      @confirm="doReconnect"
    />
  </div>
</template>

<script setup>
import { uiText } from '../resources/uiText.js'
import { ref, computed, nextTick, onMounted, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useDevicesStore } from '../stores/devices'
import { useFitRows } from '../composables/useFitRows'
import { useSmsStore } from '../stores/sms'
import { getDevice, reconnectDevice } from '../api/devices'
import { getUserSettings } from '../api/user'
import { useScreenData } from '../composables/useScreenData'
import { STATUS_META } from '../tokens'
import KpiTile from '../components/ui/KpiTile.vue'
import SectionHead from '../components/ui/SectionHead.vue'
import BaseButton from '../components/ui/BaseButton.vue'
import BaseInput from '../components/ui/BaseInput.vue'
import BaseSelect from '../components/ui/BaseSelect.vue'
import BaseToggle from '../components/ui/BaseToggle.vue'
import JbConfirm from '../components/ui/JbConfirm.vue'
import AppIcon from '../components/ui/AppIcon.vue'
import { emitToast } from '../composables/useToast'
import { useRowMotion, vFlash } from '../composables/rowMotion'
import { thStyle, tdStyle } from '../components/ui/tableStyles'

const route = useRoute()
const router = useRouter()
const store = useDevicesStore()
const smsStore = useSmsStore()
const saving = ref(false)
const reconnecting = ref(false)
const confirmDelete = ref(false)
const confirmReconnect = ref(false)

// Ёмкость очереди — серверная настройка устройства (§2 sms-dispatch-design.md), не localStorage:
// её читает гейт выдачи и видит мобильный клиент, поэтому значение обязано быть общим.
const QUEUE_CAP_MIN = 1
const QUEUE_CAP_MAX = 200
const queueCapDraft = ref(null)
const queueCapacity = computed(() => queueCapDraft.value ?? d.value?.queue_capacity ?? QUEUE_CAP_MIN)

function onQueueCapInput(val) {
  const n = parseInt(val)
  queueCapDraft.value = Number.isNaN(n) ? null : n
}

async function commitQueueCap() {
  const n = queueCapDraft.value
  queueCapDraft.value = null
  if (n == null || n === d.value?.queue_capacity) return
  if (n < QUEUE_CAP_MIN || n > QUEUE_CAP_MAX) {
    emitToast({ text: uiText.devices.queueCapacityRange(QUEUE_CAP_MIN, QUEUE_CAP_MAX), kind: 'error' })
    return
  }
  try {
    await store.updateDevice(deviceId.value, { queue_capacity: n })
    d.value.queue_capacity = n
    emitToast({ text: uiText.devices.queueCapacityUpdated })
  } catch {
    emitToast({ text: uiText.devices.updateFailed, kind: 'error' })
  }
}

// Вес Weighted RR — серверная настройка устройства (§4 sms-dispatch-design.md), тот же
// паттерн черновика, что и у queue_capacity выше: единственный источник — d.balancer_weight.
const WEIGHT_MIN = 1
const WEIGHT_MAX = 100
const balancerStrategy = ref('least_loaded')
const isWeighted = computed(() => balancerStrategy.value.endsWith('weighted_round_robin'))
// Доля веса — от суммы весов всех активных устройств: полный список нужен только при Weighted RR.
watch(isWeighted, on => { if (on) store.fetchDevices() })
const weightDraft = ref(null)
const deviceWeight = computed(() => weightDraft.value ?? d.value?.balancer_weight ?? WEIGHT_MIN)
const totalWeight = computed(() => store.devices.filter(dev => dev.is_active).reduce((s, dev) => s + (dev.device_id === deviceId.value ? deviceWeight.value : (dev.balancer_weight ?? 1)), 0))
const trafficPct = computed(() => totalWeight.value > 0 ? Math.round((deviceWeight.value / totalWeight.value) * 100) : 0)

function onWeightInput(val) {
  const n = parseInt(val)
  weightDraft.value = Number.isNaN(n) ? null : n
}

async function commitWeight() {
  const val = weightDraft.value
  weightDraft.value = null
  if (val == null) return
  const n = Math.min(WEIGHT_MAX, Math.max(WEIGHT_MIN, val))
  if (n === d.value?.balancer_weight) return
  try {
    await store.updateDevice(deviceId.value, { balancer_weight: n })
    if (d.value) d.value.balancer_weight = n
    emitToast({ text: uiText.devices.weightUpdated })
  } catch {
    emitToast({ text: uiText.devices.updateFailed, kind: 'error' })
  }
}

const deviceId = computed(() => route.params.id)
// Карточка из кэша стора: при возврате на страницу видна сразу, а перечитывается, только
// если с её загрузки менялись устройства или SMS (useScreenData ниже).
const d = ref(store.details[deviceId.value] ?? null)

const displayName = computed(() => d.value?.name ?? '')
const nameEditing = ref(false)
const nameDraft = ref('')
const nameInputEl = ref(null)

function startEditName() {
  if (!d.value) return
  nameDraft.value = d.value.name || ''
  nameEditing.value = true
  nextTick(() => nameInputEl.value?.focus())
}

function cancelNameEdit() {
  nameEditing.value = false
}

async function commitName() {
  if (!nameEditing.value) return
  nameEditing.value = false
  const val = nameDraft.value.trim()
  if (val === (d.value?.name || '')) return
  if (!val) {
    emitToast({ text: uiText.devices.emptyName, kind: 'error' })
    return
  }
  try {
    await store.updateDevice(deviceId.value, { name: val })
    d.value.name = val
    emitToast({ text: uiText.devices.nameUpdated })
  } catch {
    emitToast({ text: uiText.devices.updateNameFailed, kind: 'error' })
  }
}

defineExpose({ queueCapacity, onQueueCapInput, commitQueueCap, deviceWeight, onWeightInput, commitWeight, balancerStrategy, isWeighted, nameEditing, nameDraft, startEditName, cancelNameEdit, commitName })

async function load() {
  try {
    d.value = store.details[deviceId.value] = await getDevice(deviceId.value)
    return true
  } catch (e) {
    router.push('/devices')
    return false
  }
}

// При сбое load уводит на список устройств — тост нужен только об успехе.
async function refresh() {
  if (await load()) emitToast({ text: uiText.devices.dataUpdated })
}

const simOptions = computed(() => {
  const sims = (d.value?.sim_list || []).map(s => ({
    value: s.id,
    label: uiText.devices.simDetails(s.slot, s.operator, s.phone_number),
  }))
  return [
    { value: '', label: uiText.common.automatic },
    ...sims,
  ]
})

const simSummary = computed(() => {
  const sims = d.value?.sim_list || []
  if (!sims.length) return uiText.devices.noSimAvailable
  return sims.map(s => s.operator).filter(Boolean).join(' · ') || uiText.common.unavailable
})

function simTooltip(s) {
  const parts = []
  if (s.carrier_id != null) parts.push(uiText.devices.carrierId(s.carrier_id))
  return parts.join('\n')
}

const recentSms = computed(() =>
  smsStore.recentList.filter(r => r.requested_device_id === deviceId.value || r.device_took_id === deviceId.value))
// от 10 сообщений блок растягивается до низа страницы и показывает столько строк, сколько влезает.
// Меньше 10 — блок высотой по строкам, и замер, задающий высоту строк, зациклился бы сам на себе:
// таблица тогда берёт фиксированную высоту строки и замер не читает.
const ROW_MIN = 36
const recentEl = ref(null)
const fit = useFitRows(recentEl, { min: ROW_MIN })
const fillRecent = computed(() => recentSms.value.length >= 10)
const visibleSms = computed(() => fillRecent.value ? recentSms.value.slice(0, Math.max(10, fit.count)) : recentSms.value)
const rowMotion = useRowMotion(() => visibleSms.value.map(r => r.id))

const settingRowStyle = {
  display: 'flex',
  alignItems: 'flex-start',
  gap: '12px',
  padding: '10px 0',
  borderTop: '1px solid var(--border-sub)',
  flexWrap: 'wrap',
}

function formatTime(ts) {
  if (!ts) return uiText.common.unavailable
  const date = new Date(typeof ts === 'number' ? ts * 1000 : ts)
  return date.toLocaleTimeString('ru-RU', { hour: '2-digit', minute: '2-digit', second: '2-digit' })
}

async function setActive(val) {
  saving.value = true
  try {
    await store.updateDevice(deviceId.value, { is_active: val })
    if (d.value) d.value.is_active = val
    emitToast({ text: val ? uiText.common.deviceActivated : uiText.common.deviceDeactivated })
  } catch {
    emitToast({ text: uiText.devices.updateFailed, kind: 'error' })
  } finally {
    saving.value = false
  }
}

async function setDefaultSim(val) {
  saving.value = true
  try {
    await store.updateDevice(deviceId.value, { default_sim_id: val })
    if (d.value) d.value.default_sim_id = val || null
    emitToast({ text: uiText.devices.defaultSimUpdated })
  } catch {
    emitToast({ text: uiText.devices.updateFailed, kind: 'error' })
  } finally {
    saving.value = false
  }
}

async function doReconnect() {
  confirmReconnect.value = false
  if (!d.value?.is_online) return
  reconnecting.value = true
  try {
    await reconnectDevice(deviceId.value)
    emitToast({ text: uiText.devices.reconnectSent })
  } catch {
    emitToast({ text: uiText.devices.reconnectFailed, kind: 'error' })
  } finally {
    reconnecting.value = false
  }
}

async function doDelete() {
  const name = d.value?.name
  try {
    await store.removeDevice(deviceId.value)
    emitToast({ text: uiText.common.deviceUnbound(name) })
    router.push('/devices')
  } catch {
    emitToast({ text: uiText.common.unbindFailed, kind: 'error' })
  }
  confirmDelete.value = false
}

watch(deviceId, id => { d.value = store.details[id] ?? null })

useScreenData({
  key: () => 'device:' + deviceId.value,
  kinds: ['device', 'sms'],
  hasData: () => d.value != null,
  load: async () => {
    const ok = await load()
    await smsStore.fetchRecent()
    return ok
  },
})

onMounted(() => {
  getUserSettings().then(({ data }) => { balancerStrategy.value = data.balancer_strategy }).catch(() => {})
})
</script>
