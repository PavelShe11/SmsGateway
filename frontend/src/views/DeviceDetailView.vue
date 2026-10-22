<template>
  <div style="flex:1;display:flex;flex-direction:column;background:var(--bg-page);color:var(--fg);min-height:0">

    <Teleport to="#az-topbar-title">
      <input v-if="nameEditing" ref="nameInputEl" v-model="nameDraft" maxlength="255"
        style="width:100%;height:28px;box-sizing:border-box;background:var(--bg-input);border:1px solid #FF6400;border-radius:6px;padding:0 8px;font-size:16px;font-weight:800;color:var(--fg);letter-spacing:-0.02em;outline:none;font-family:inherit"
        @blur="commitName" @keyup.enter="$event.target.blur()" @keyup.esc="cancelNameEdit"
      />
      <span v-else @click="startEditName" title="Нажмите, чтобы переименовать"
        style="display:block;font-size:16px;font-weight:800;color:var(--fg);letter-spacing:-0.02em;white-space:nowrap;overflow:hidden;text-overflow:ellipsis;cursor:pointer;border-radius:6px;padding:2px 4px;margin:-2px -4px;transition:background 80ms"
        @mouseenter="e=>e.currentTarget.style.background='var(--row-hover)'"
        @mouseleave="e=>e.currentTarget.style.background='transparent'"
      >{{ displayName }}</span>
    </Teleport>

    <Teleport to="#az-topbar-extra">
      <template v-if="!actionsCompact">
        <BaseButton variant="secondary" icon="refresh" hotkey="device.refresh" @click="refresh">Обновить</BaseButton>
      </template>
      <template v-else>
        <div ref="overflowBtnEl" data-overflow-root style="display:inline-flex;flex-shrink:0">
          <button data-overflow-root @click="overflowOpen = !overflowOpen"
            style="width:30px;height:30px;border-radius:6px;border:1px solid var(--border-str);background:transparent;display:inline-flex;align-items:center;justify-content:center;cursor:pointer;color:var(--fg-muted);transition:background 80ms"
            @mouseenter="e=>e.currentTarget.style.background='var(--row-hover)'"
            @mouseleave="e=>e.currentTarget.style.background='transparent'">
            <AppIcon name="moreVertical" :size="16" color="currentColor"/>
          </button>
        </div>
        <Teleport to="body">
          <div v-if="overflowOpen" data-overflow-root :style="overflowMenuStyle">
            <div @click="refresh(); overflowOpen=false"
              style="height:36px;padding:0 14px;display:flex;align-items:center;gap:10px;cursor:pointer;font-size:13px;color:var(--fg);transition:background 80ms"
              @mouseenter="e=>e.currentTarget.style.background='var(--row-hover)'"
              @mouseleave="e=>e.currentTarget.style.background='transparent'">
              <AppIcon name="refresh" :size="14" color="var(--fg-muted)"/>
              <span style="flex:1">Обновить</span>
              <KeyHint id="device.refresh"/>
            </div>
          </div>
        </Teleport>
      </template>
    </Teleport>

    <div v-if="!d" style="flex:1;padding:24px;font-family:'JetBrains Mono',monospace;color:var(--fg-muted)">
      // загрузка...
    </div>

    <div v-else style="flex:1;min-height:0;overflow-y:auto;overflow-x:hidden;padding:20px;display:flex;flex-direction:column;gap:16px">

      <!-- KPI strip -->
      <div class="az-grid-3">
        <KpiTile
          label="Батарея"
          :value="d.is_online ? `${d.battery}%` : '—'"
          :sub="d.is_online ? (d.is_charging ? 'заряжается' : 'от батареи') : 'offline'"
          icon="battery"
        />
        <KpiTile
          label="Очередь"
          :value="d.is_online ? String(d.queue) : '—'"
          :sub="d.is_online ? (d.queue > 0 ? 'в ожидании' : 'простой') : 'offline'"
          icon="layers"
        />
        <KpiTile
          label="SIM карты"
          :value="String((d.sim_list || []).length || '—')"
          :sub="simSummary"
          icon="smartphone"
        />
      </div>

      <!-- Settings + SIM cards -->
      <div class="az-grid-2">
        <div style="background:var(--bg-card);border:1px solid var(--border-sub);border-radius:10px;padding:16px">
          <SectionHead>Настройки</SectionHead>

          <div :style="settingRowStyle">
            <div style="flex:1 1 160px">
              <div style="font-size:13px;font-weight:600;color:var(--fg)">Активно</div>
              <div style="font-size:12px;color:var(--fg-muted);margin-top:2px">Отключить — перестанет отправлять.</div>
            </div>
            <BaseToggle :modelValue="d.is_active" :disabled="saving" @update:modelValue="setActive"/>
          </div>

          <div :style="settingRowStyle">
            <div style="flex:1 1 160px">
              <div style="font-size:13px;font-weight:600;color:var(--fg)">Ёмкость очереди</div>
              <div style="font-size:12px;color:var(--fg-muted);margin-top:2px">Макс. количество SMS, которые могут ожидать отправки на этом устройстве.</div>
            </div>
            <div style="display:inline-flex;align-items:center;gap:6px;font-family:'JetBrains Mono',monospace;font-size:12px;color:var(--fg-muted);white-space:nowrap;flex-shrink:0">
              <span :title="d.backlog > 0 ? `${d.queue} назначено + ${d.backlog} ожидает свободного места` : null">{{ d.queue }}<template v-if="d.backlog > 0"> + <span style="color:#FF6400">{{ d.backlog }}</span></template> /</span>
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
              <div style="font-size:13px;font-weight:600;color:var(--fg)">SIM по умолчанию</div>
              <div style="font-size:12px;color:var(--fg-muted);margin-top:2px">Используется, если SIM не указана.</div>
            </div>
            <BaseSelect :modelValue="d.default_sim_id || ''" :options="simOptions" @update:modelValue="setDefaultSim"/>
          </div>

          <div v-if="isWeighted" :style="settingRowStyle">
            <div style="flex:1 1 160px">
              <div style="font-size:13px;font-weight:600;color:var(--fg)">Вес (Weighted RR)</div>
              <div style="font-size:12px;color:var(--fg-muted);margin-top:2px">SMS подряд через это устройство до перехода к следующему.</div>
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
              <span style="font-family:'JetBrains Mono',monospace;font-size:12px;color:var(--fg-muted);white-space:nowrap">{{ trafficPct }}% трафика</span>
            </div>
          </div>

          <div v-if="isWeighted" style="margin-top:4px;padding:12px;background:var(--bg-editor);border:1px solid var(--border-sub);border-radius:8px">
            <div style="font-size:10px;font-weight:700;color:var(--fg-muted);text-transform:uppercase;letter-spacing:0.06em;margin-bottom:8px">Доля трафика</div>
            <div style="display:flex;align-items:center;gap:10px">
              <div style="flex:1;height:4px;background:var(--row-hover);border-radius:2px;overflow:hidden">
                <div :style="{ height:'100%', width: trafficPct + '%', background: '#FF6400', borderRadius:'2px', transition:'width 150ms' }"/>
              </div>
              <span style="font-family:'JetBrains Mono',monospace;font-size:12px;font-weight:700;color:#FF6400;flex-shrink:0">{{ trafficPct }}%</span>
              <span style="font-size:12px;color:var(--fg-muted);flex-shrink:0;white-space:nowrap">{{ deviceWeight }} из {{ totalWeight }} SMS</span>
            </div>
          </div>

          <div style="display:flex;gap:6px;margin-top:12px;justify-content:flex-end;border-top:1px solid var(--border-sub);padding-top:12px">
            <BaseButton data-test="reconnect" variant="secondary" icon="rotateCcw" hotkey="ctx.reconnect" :disabled="!d.is_online || reconnecting" @click="confirmReconnect = true">Переподключить</BaseButton>
            <BaseButton variant="destructive" icon="unlink" hotkey="ctx.delete" @click="confirmDelete = true">Отвязать</BaseButton>
          </div>
        </div>

        <div style="background:var(--bg-card);border:1px solid var(--border-sub);border-radius:10px;padding:16px">
          <SectionHead>
            SIM карты
            <template v-if="!d.is_online && (d.sim_list || []).length" #right>
              <span style="font-size:10px;color:var(--fg-disabled);font-family:'JetBrains Mono',monospace">last known</span>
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
                <div style="font-size:13px;font-weight:600;color:var(--fg)">Слот {{ s.slot }}</div>
                <div style="font-size:11px;color:var(--fg-muted)">{{ s.operator || '—' }}</div>
                <div v-if="s.phone_number" style="font-size:11px;color:var(--fg-muted);font-family:'JetBrains Mono',monospace;margin-top:1px">{{ s.phone_number }}</div>
              </div>
              <span v-if="d.is_online" style="font-size:11px;color:var(--sem-success);font-weight:600">сигнал ок</span>
            </div>
            <div v-if="!(d.sim_list || []).length" style="font-size:12px;color:var(--fg-muted);padding:8px;font-family:'JetBrains Mono',monospace">// SIM не обнаружены</div>
          </div>
        </div>
      </div>

      <!-- Recent activity -->
      <div style="background:var(--bg-card);border:1px solid var(--border-sub);border-radius:10px;padding:16px">
        <SectionHead>
          Последние сообщения
          <template #right>
            <BaseButton variant="ghost" size="sm" iconRight="chevronRight" hotkey="ctx.open" @click="$router.push('/sms')">Все</BaseButton>
          </template>
        </SectionHead>

        <div class="az-noscroll-x">
        <table v-if="recentSms.length" style="min-width:560px;width:100%;border-collapse:collapse;font-family:inherit;font-size:12px">
          <thead>
            <tr>
              <th :style="thStyle">ВРЕМЯ</th>
              <th :style="thStyle">НАПР.</th>
              <th :style="thStyle">СТАТУС</th>
              <th :style="thStyle">ТЕЛЕФОН</th>
              <th :style="thStyle">ТЕКСТ</th>
              <th :style="thStyle">SIM</th>
            </tr>
          </thead>
          <TransitionGroup tag="tbody" v-bind="rowMotion">
            <tr v-for="r in recentSms" :key="r.id" v-flash>
              <td :style="{ ...tdStyle, fontFamily: '\'JetBrains Mono\', monospace', fontSize: '11px', color: 'var(--fg-muted)' }">{{ formatTime(r.created_at) }}</td>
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
              <td :style="{ ...tdStyle, fontFamily: '\'JetBrains Mono\', monospace', fontSize: '11px', color: 'var(--fg-muted)' }">{{ r.sim_took_slot != null ? `Слот ${r.sim_took_slot}` : '—' }}</td>
            </tr>
          </TransitionGroup>
        </table>
        </div>
        <div v-if="!recentSms.length" style="font-size:13px;color:var(--fg-muted);padding:8px 4px">Сообщений нет.</div>
      </div>
    </div>

    <JbConfirm
      :open="confirmDelete"
      title="Отвязать устройство?"
      :body="`Устройство «${d?.name}» будет отвязано и отключено от шлюза.`"
      confirm-label="Отвязать"
      destructive
      @cancel="confirmDelete = false"
      @confirm="doDelete"
    />

    <JbConfirm
      data-test="reconnect-confirm"
      :open="confirmReconnect"
      title="Переподключить агент?"
      body="Устройство ненадолго отключится от шлюза, активные SMS вернутся в очередь."
      confirm-label="Переподключить"
      @cancel="confirmReconnect = false"
      @confirm="doReconnect"
    />
  </div>
</template>

<script setup>
import { ref, computed, nextTick, onMounted, onBeforeUnmount, watch, inject } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useDevicesStore } from '../stores/devices'
import { useSmsStore } from '../stores/sms'
import { getDevice, reconnectDevice } from '../api/devices'
import { getUserSettings } from '../api/user'
import { useServerEvents } from '../composables/useServerEvents'
import { useHotkey } from '../composables/hotkeys'
import KeyHint from '../components/hotkeys/KeyHint.vue'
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
const { on } = useServerEvents()
let unsubscribe = []

const d = ref(null)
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
    emitToast({ text: `Ёмкость очереди: от ${QUEUE_CAP_MIN} до ${QUEUE_CAP_MAX}`, kind: 'error' })
    return
  }
  try {
    await store.updateDevice(deviceId.value, { queue_capacity: n })
    d.value.queue_capacity = n
    emitToast({ text: 'Ёмкость очереди обновлена' })
  } catch {
    emitToast({ text: 'Не удалось обновить', kind: 'error' })
  }
}

// Вес Weighted RR — серверная настройка устройства (§4 sms-dispatch-design.md), тот же
// паттерн черновика, что и у queue_capacity выше: единственный источник — d.balancer_weight.
const WEIGHT_MIN = 1
const WEIGHT_MAX = 100
const balancerStrategy = ref('least_loaded')
const isWeighted = computed(() => balancerStrategy.value.endsWith('weighted_round_robin'))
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
    emitToast({ text: 'Вес обновлён' })
  } catch {
    emitToast({ text: 'Не удалось обновить', kind: 'error' })
  }
}

const deviceId = computed(() => route.params.id)

const displayName = computed(() => d.value?.name ?? store.devices.find(dev => dev.device_id === deviceId.value)?.name ?? '')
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
    emitToast({ text: 'Имя не может быть пустым', kind: 'error' })
    return
  }
  try {
    await store.updateDevice(deviceId.value, { name: val })
    d.value.name = val
    emitToast({ text: 'Имя устройства обновлено' })
  } catch {
    emitToast({ text: 'Не удалось обновить имя', kind: 'error' })
  }
}

defineExpose({ queueCapacity, onQueueCapInput, commitQueueCap, deviceWeight, onWeightInput, commitWeight, balancerStrategy, isWeighted, nameEditing, nameDraft, startEditName, cancelNameEdit, commitName })

const topbarW = inject('topbarW', ref(1000))
const actionsCompact = computed(() => topbarW.value < 500)
// В компактном режиме кнопки «Обновить» нет (она в меню «⋮») — клавиша работает и без неё.
useHotkey('device.refresh', () => refresh(), { enabled: actionsCompact })

const overflowOpen  = ref(false)
const overflowBtnEl = ref(null)
const overflowMenuStyle = computed(() => {
  const rect = overflowBtnEl.value?.getBoundingClientRect()
  if (!rect) return { display: 'none' }
  return {
    position: 'fixed',
    top:      `${rect.bottom + 4}px`,
    right:    `${window.innerWidth - rect.right}px`,
    background:   'var(--bg-card)',
    border:       '1px solid var(--border-str)',
    borderRadius: '10px',
    zIndex:       9999,
    minWidth:     '190px',
    boxShadow:    '0 8px 28px rgba(0,0,0,0.5)',
    padding:      '4px 0',
  }
})
function onDocClickOverflow(e) {
  if (!overflowOpen.value) return
  if (!e.target.closest('[data-overflow-root]')) overflowOpen.value = false
}

async function load() {
  try {
    d.value = await getDevice(deviceId.value)
    store.syncDevice(d.value)
    return true
  } catch (e) {
    router.push('/devices')
  }
}

// При сбое load уводит на список устройств — тост нужен только об успехе.
async function refresh() {
  if (await load()) emitToast({ text: 'Данные обновлены' })
}

const simOptions = computed(() => {
  const sims = (d.value?.sim_list || []).map(s => ({
    value: s.id,
    label: `Слот ${s.slot}${s.operator ? ` · ${s.operator}` : ''}${s.phone_number ? ` · ${s.phone_number}` : ''}`,
  }))
  return [
    { value: '', label: 'Авто' },
    ...sims,
  ]
})

const simSummary = computed(() => {
  const sims = d.value?.sim_list || []
  if (!sims.length) return 'нет SIM'
  return sims.map(s => s.operator).filter(Boolean).join(' · ') || '—'
})

function simTooltip(s) {
  const parts = []
  if (s.carrier_id != null) parts.push(`Carrier ID: ${s.carrier_id}`)
  return parts.join('\n')
}

const recentSms = computed(() =>
  smsStore.recentList.filter(r => r.requested_device_id === deviceId.value || r.device_took_id === deviceId.value).slice(0, 10)
)
const rowMotion = useRowMotion(() => recentSms.value.map(r => r.id))

const settingRowStyle = {
  display: 'flex',
  alignItems: 'flex-start',
  gap: '12px',
  padding: '10px 0',
  borderTop: '1px solid var(--border-sub)',
  flexWrap: 'wrap',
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
    emitToast({ text: `Устройство ${val ? 'активировано' : 'деактивировано'}` })
  } catch {
    emitToast({ text: 'Не удалось обновить', kind: 'error' })
  } finally {
    saving.value = false
  }
}

async function setDefaultSim(val) {
  saving.value = true
  try {
    await store.updateDevice(deviceId.value, { default_sim_id: val })
    if (d.value) d.value.default_sim_id = val || null
    emitToast({ text: 'SIM по умолчанию обновлена' })
  } catch {
    emitToast({ text: 'Не удалось обновить', kind: 'error' })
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
    emitToast({ text: 'Команда переподключения отправлена' })
  } catch {
    emitToast({ text: 'Не удалось переподключить', kind: 'error' })
  } finally {
    reconnecting.value = false
  }
}

async function doDelete() {
  const name = d.value?.name
  try {
    await store.removeDevice(deviceId.value)
    emitToast({ text: `Устройство «${name}» отвязано` })
    router.push('/devices')
  } catch {
    emitToast({ text: 'Не удалось отвязать', kind: 'error' })
  }
  confirmDelete.value = false
}

watch(deviceId, load)

onMounted(() => {
  load()
  getUserSettings().then(({ data }) => { balancerStrategy.value = data.balancer_strategy }).catch(() => {})
  smsStore.fetchRecent()
  document.addEventListener('click', onDocClickOverflow, { capture: true })

  unsubscribe.push(on('sms', () => load()))
  unsubscribe.push(on('device', () => load()))
})

onBeforeUnmount(() => {
  document.removeEventListener('click', onDocClickOverflow, { capture: true })
  unsubscribe.forEach(off => off())
  unsubscribe = []
})
</script>
