<template>
  <div style="flex:1;display:flex;flex-direction:column;background:var(--bg-page);color:var(--fg);min-height:0">
    <div style="flex:1;overflow:auto;padding:20px;display:flex;flex-direction:column;gap:16px">

      <div v-if="loading" style="font-size:15px;color:var(--fg-muted)">{{ uiText.common.loading }}</div>

      <template v-else>
        <!-- Edge case banners -->
        <div v-if="noDevs" style="padding:11px 16px;border-radius:10px;background:rgba(232,64,64,0.08);border:1px solid rgba(232,64,64,0.25);display:flex;align-items:center;gap:10px;font-size:15px;color:var(--sem-error)">
          <AppIcon name="alertTriangle" :size="14" color="currentColor"/>
          <span><strong>{{ uiText.balancing.noOnlineDevices }}</strong> {{ uiText.balancing.noAvailableDevice }}</span>
        </div>
        <div v-else-if="singleDev" style="padding:11px 16px;border-radius:10px;background:rgba(245,158,11,0.08);border:1px solid rgba(245,158,11,0.25);display:flex;align-items:center;gap:10px;font-size:15px;color:var(--sem-warning)">
          <AppIcon name="info" :size="14" color="currentColor"/>
          <span>{{ uiText.balancing.singleDevice }}</span>
        </div>

        <!-- Strategy cards -->
        <div>
          <SectionHead :italic="uiText.balancing.strategy">
            <template #right>
              <CycleKeys group="opt" :ids="STRATS.map(x => x.id)" :model-value="activeCard" @update:model-value="handleSelect"/>
            </template>
          </SectionHead>
          <div class="strategy-grid">
            <button
              v-for="s in STRATS"
              :key="s.id"
              :disabled="saving"
              @click="handleSelect(s.id)"
              :style="strategyCardStyle(activeCard === s.id)"
            >
              <div style="display:flex;align-items:flex-start;justify-content:space-between;gap:8px">
                <AppIcon :name="s.icon" :size="18" :color="activeCard === s.id ? '#FF6400' : 'var(--fg-muted)'"/>
                <span v-if="s.hasState" style="font-size:11px;font-weight:700;letter-spacing:0.06em;text-transform:uppercase;padding:2px 7px;border-radius:4px;background:var(--bg-editor);color:var(--fg-muted);flex-shrink:0">{{ uiText.balancing.stateful }}</span>
              </div>
              <div>
                <div :style="{ fontFamily: 'inherit', fontSize:'15px', fontWeight:700, color: activeCard === s.id ? '#FF6400' : '#FFFFFF', marginBottom:'5px' }">{{ s.label }}</div>
                <div style="font-size:14px;color:var(--fg);line-height:1.65;text-align:left">{{ s.desc }}</div>
              </div>
            </button>
          </div>
        </div>

        <!-- Weighted mode: доли одинаковы у обоих режимов, ровность — нет; выбор пользователя. -->
        <div v-if="showModes" style="background:var(--bg-card);border:1px solid var(--border-sub);border-radius:10px;padding:16px">
          <SectionHead>{{ uiText.balancing.weightedMode }}</SectionHead>
          <div style="display:flex;align-items:center;gap:14px;flex-wrap:wrap">
            <PeriodSwitch class="weighted-mode" :modelValue="weightedMode" :options="modeOptions" @update:modelValue="handleMode"/>
            <span style="font-size:14px;color:var(--fg-muted);font-family:'JetBrains Mono',monospace">{{ activeModeHint }}</span>
          </div>
        </div>

        <!-- Device weights (Weighted RR only) -->
        <div v-if="showWeights" style="background:var(--bg-card);border:1px solid var(--border-sub);border-radius:10px;padding:16px">
          <SectionHead>
            {{ uiText.balancing.deviceWeights }}
            <template #right>
              <span style="font-size:14px;color:var(--fg-muted)">{{ uiText.balancing.totalWeight }} <span style="font-family:'JetBrains Mono',monospace;font-weight:700;color:var(--fg)">{{ totalWeight }}</span></span>
            </template>
          </SectionHead>
          <div style="font-size:15px;color:var(--fg-muted);margin-bottom:12px">{{ uiText.balancing.weightHelp }}</div>

          <div style="display:flex;align-items:center;gap:12px;padding-bottom:14px;margin-bottom:12px;border-bottom:1px solid var(--border-sub)">
            <div style="flex:1">
              <div style="font-size:15px;font-weight:600">{{ uiText.balancing.defaultWeight }}</div>
              <div style="font-size:14px;color:var(--fg-muted);margin-top:2px">{{ uiText.balancing.defaultWeightHelp }}</div>
            </div>
            <BaseInput
              type="number"
              mono
              :min="1"
              :max="100"
              :model-value="String(defaultWeightDraft ?? deviceDefaults.balancer_weight)"
              @update:modelValue="onDefaultWeightInput"
              :style="{ width: '68px' }"
            />
          </div>

          <BaseInput
            v-if="needPaging"
            v-model="weightQuery"
            icon="search"
            :placeholder="uiText.common.searchDevicePlaceholder"
            full
            style="margin-bottom:8px"
          />
          <div v-if="!pagedDevs.length" style="font-size:15px;color:var(--fg-muted);padding:10px 0">{{ uiText.balancing.noResults }}</div>
          <div v-for="(d, i) in pagedDevs" :key="d.device_id" class="weight-row" :style="{ display:'flex', alignItems:'center', gap:'12px', padding:'10px 0', borderTop: i === 0 ? 'none' : '1px solid var(--row-hover)' }">
            <div class="weight-device">
              <span :style="{ width:'7px', height:'7px', borderRadius:'50%', background: d.is_online ? 'var(--sem-success)' : 'var(--fg-disabled)', flexShrink:0 }"/>
              <span style="font-size:15px;font-weight:600;overflow:hidden;text-overflow:ellipsis;white-space:nowrap">{{ d.name }}</span>
              <span v-if="!d.is_online" style="font-size:11px;color:var(--fg-muted);flex-shrink:0">{{ uiText.common.offline }}</span>
            </div>
            <BaseInput
              type="number"
              mono
              :min="1"
              :max="100"
              :model-value="String(weightOf(d))"
              @update:modelValue="v => onWeightInput(d.device_id, v)"
              :style="{ width: '68px' }"
            />
            <div class="weight-share">
              <div style="flex:1;height:6px;background:var(--row-hover);border-radius:3px;overflow:hidden">
                <div :style="{ height:'100%', width: weightPct(d) + '%', background: '#FF6400', borderRadius:'3px', transition:'width 150ms' }"/>
              </div>
              <span style="font-family:'JetBrains Mono',monospace;font-size:14px;font-weight:700;color:var(--fg-muted);width:36px;text-align:right;flex-shrink:0">{{ uiText.common.percentage(weightPct(d)) }}</span>
            </div>
          </div>

          <Pagination
            v-if="needPaging"
            :page="safePage" :total-pages="totalPages" :total="filteredDevs.length" :page-size="WEIGHTS_PAGE_SIZE"
            style="border:1px solid var(--border-sub);border-radius:8px;margin-top:8px"
            @page="weightPage = $event"
          />

          <div style="display:flex;justify-content:flex-end;margin-top:12px;padding-top:12px;border-top:1px solid var(--border-sub)">
            <BaseButton variant="primary" hotkey="ctx.save" :disabled="!weightsDirty || savingWeights" @click="saveWeights">{{ uiText.balancing.saveWeights }}</BaseButton>
          </div>
        </div>
      </template>

    </div>
  </div>
</template>

<script setup>
import { uiText } from '../../resources/uiText.js'
import { ref, reactive, computed, watch, onMounted } from 'vue'
import { useDevicesStore } from '../../stores/devices'
import { getUserSettings, updateBalancerStrategy, updateDeviceDefaults } from '../../api/user'
import SectionHead from '../ui/SectionHead.vue'
import BaseInput from '../ui/BaseInput.vue'
import BaseButton from '../ui/BaseButton.vue'
import Pagination from '../ui/Pagination.vue'
import PeriodSwitch from '../ui/PeriodSwitch.vue'
import AppIcon from '../ui/AppIcon.vue'
import CycleKeys from '../hotkeys/CycleKeys.vue'
import { emitToast } from '../../composables/useToast'

// weights-changed отделён от changed: стратегия и веса — два независимых изменения,
// и одно поле в сводке модалки затирало бы второе. Payload false означает откат —
// сохранение не удалось, и строке в сводке взяться не с чего.
const emit = defineEmits(['changed', 'weights-changed', 'defaults-changed'])

const devicesStore = useDevicesStore()

// Карточек четыре, но взвешенная разворачивается в два режима: доли одинаковы,
// различается только ровность (nginx smooth vs. нативный подряд) — выбор пользователя,
// а не два несвязанных пункта списка.
const STRATS = [
  { id: 'random',       label: uiText.balancing.random,       icon: 'shuffle',   desc: uiText.balancing.randomDescription, hasState: false },
  { id: 'round_robin',  label: uiText.balancing.roundRobin,  icon: 'rotateCcw', desc: uiText.balancing.roundRobinDescription, hasState: true },
  { id: 'weighted',     label: uiText.balancing.weightedRoundRobin,  icon: 'layers',    desc: uiText.balancing.weightedDescription, hasState: true },
  { id: 'least_loaded', label: uiText.balancing.leastLoaded, icon: 'activity',  desc: uiText.balancing.leastLoadedDescription, hasState: false },
]

const WEIGHTED_MODES = [
  { id: 'weighted_round_robin',        label: uiText.balancing.sequential,     hint: uiText.balancing.sequentialExample },
  { id: 'smooth_weighted_round_robin', label: uiText.balancing.smooth, hint: uiText.balancing.smoothExample },
]
const modeOptions = WEIGHTED_MODES.map(m => ({ value: m.id, label: m.label }))

const loading = ref(true)
const saving = ref(false)
const strategy = ref('least_loaded')       // дефолт совпадает с сервером (см. UserHandler)
const weightedMode = ref('weighted_round_robin')

// Вес, с которым заводится следующее привязанное устройство, — общий слепок аккаунта
// (user_device_defaults), редактируется здесь же, рядом с весами уже привязанных
// устройств. is_active/queue_capacity в нём тоже есть, но этот экран их не показывает —
// везёт нетронутыми, потому что PATCH принимает слепок только целиком.
const deviceDefaults = reactive({ is_active: true, queue_capacity: 30, balancer_weight: 1 })

// Карточка «Weighted RR» подсвечена при любом из двух взвешенных значений стратегии.
const activeCard  = computed(() => WEIGHTED_MODES.some(m => m.id === strategy.value) ? 'weighted' : strategy.value)
const showModes   = computed(() => activeCard.value === 'weighted')
const showWeights = computed(() => activeCard.value === 'weighted')
const activeModeHint = computed(() => WEIGHTED_MODES.find(m => m.id === weightedMode.value)?.hint)

const onlineDevs = computed(() => devicesStore.devices.filter(d => d.is_online && d.is_active))
const activeDevs = computed(() => devicesStore.devices.filter(d => d.is_active))
// Поиск и страницы нужны, только когда устройства не умещаются на одной странице.
// Правки весов лежат в weightDrafts по device_id, поэтому переживают смену страницы и поиска.
const WEIGHTS_PAGE_SIZE = 10
const weightQuery = ref('')
const weightPage = ref(1)
const needPaging = computed(() => activeDevs.value.length > WEIGHTS_PAGE_SIZE)
const filteredDevs = computed(() => {
  const q = weightQuery.value.trim().toLowerCase()
  if (!q) return activeDevs.value
  return activeDevs.value.filter(d => d.name?.toLowerCase().includes(q) || d.device_id.toLowerCase().includes(q))
})
const totalPages = computed(() => Math.max(1, Math.ceil(filteredDevs.value.length / WEIGHTS_PAGE_SIZE)))
const safePage = computed(() => Math.min(weightPage.value, totalPages.value))
const pagedDevs = computed(() => needPaging.value
  ? filteredDevs.value.slice((safePage.value - 1) * WEIGHTS_PAGE_SIZE, safePage.value * WEIGHTS_PAGE_SIZE)
  : activeDevs.value)
watch(weightQuery, () => { weightPage.value = 1 })

const noDevs     = computed(() => onlineDevs.value.length === 0)
const singleDev  = computed(() => onlineDevs.value.length === 1)

onMounted(async () => {
  // Весам нужны все устройства, а полный список больше не грузится на каждом экране.
  devicesStore.fetchDevices()
  try {
    const { data } = await getUserSettings()
    strategy.value = data.balancer_strategy
    if (WEIGHTED_MODES.some(m => m.id === strategy.value)) weightedMode.value = strategy.value
    if (data.device_defaults) Object.assign(deviceDefaults, data.device_defaults)
  } catch {
    emitToast({ text: uiText.balancing.loadSettingsFailed, kind: 'error' })
  } finally {
    loading.value = false
  }
})

// Выбор карточки «Weighted RR» отправляет последний выбранный режим, а не новое
// значение: пользователь выбирает семейство, режим внутри него запомнен.
async function handleSelect(cardId) {
  if (saving.value) return
  await apply(cardId === 'weighted' ? weightedMode.value : cardId)
}

async function handleMode(modeId) {
  if (saving.value) return
  weightedMode.value = modeId
  await apply(modeId)
}

async function apply(value) {
  const prev = strategy.value
  if (value === prev) return
  strategy.value = value                    // оптимистично: карточка подсвечивается сразу
  saving.value = true
  try {
    await updateBalancerStrategy(value)
    const label = STRATS.find(s => s.id === activeCard.value)?.label ?? value
    emit('changed', uiText.balancing.strategyUpdated(label))
  } catch {
    strategy.value = prev                   // откат, иначе UI разойдётся с сервером
    emitToast({ text: uiText.balancing.changeStrategyFailed, kind: 'error' })
  } finally {
    saving.value = false
  }
}

// Вес читается прямо из устройства — второго источника (localStorage) больше нет.
// Правки (веса устройств и вес по умолчанию для новых) копятся черновиком до нажатия
// «Сохранить веса»: сохраняются только изменённые значения.
const WEIGHT_MIN = 1
const WEIGHT_MAX = 100
const clampWeight = n => Math.min(WEIGHT_MAX, Math.max(WEIGHT_MIN, n))

const weightDrafts = ref({})
const defaultWeightDraft = ref(null)
const savingWeights = ref(false)

function weightOf(d) {
  return weightDrafts.value[d.device_id] ?? d.balancer_weight ?? 1
}
const totalWeight = computed(() => activeDevs.value.reduce((s, d) => s + weightOf(d), 0))
function weightPct(d) {
  return totalWeight.value > 0 ? Math.round((weightOf(d) / totalWeight.value) * 100) : 0
}

function onWeightInput(deviceId, val) {
  const n = parseInt(val)
  weightDrafts.value = { ...weightDrafts.value, [deviceId]: Number.isNaN(n) ? null : n }
}
function onDefaultWeightInput(val) {
  const n = parseInt(val)
  defaultWeightDraft.value = Number.isNaN(n) ? null : n
}

const changedDevs = computed(() => activeDevs.value.filter(d => {
  const draft = weightDrafts.value[d.device_id]
  return draft != null && clampWeight(draft) !== (d.balancer_weight ?? 1)
}))
const defaultChanged = computed(() =>
  defaultWeightDraft.value != null && clampWeight(defaultWeightDraft.value) !== deviceDefaults.balancer_weight)
const weightsDirty = computed(() => changedDevs.value.length > 0 || defaultChanged.value)

async function saveWeights() {
  if (!weightsDirty.value || savingWeights.value) return
  savingWeights.value = true
  const devs = changedDevs.value
  const defWeight = defaultChanged.value ? clampWeight(defaultWeightDraft.value) : null
  // Эмит идёт ДО сетевого вызова: сводка модалки собирается при закрытии и не должна
  // зависеть от того, успел ли вернуться PATCH.
  if (devs.length) emit('weights-changed')
  if (defWeight != null) emit('defaults-changed')
  try {
    const tasks = devs.map(async d => {
      const n = clampWeight(weightDrafts.value[d.device_id])
      try {
        await devicesStore.updateDevice(d.device_id, { balancer_weight: n })
        weightDrafts.value = { ...weightDrafts.value, [d.device_id]: null }
        return true
      } catch {
        return false
      }
    })
    if (defWeight != null) {
      // PATCH принимает слепок только целиком; is_active/queue_capacity едут нетронутыми.
      tasks.push((async () => {
        try {
          await updateDeviceDefaults({ ...deviceDefaults, balancer_weight: defWeight })
          deviceDefaults.balancer_weight = defWeight
          defaultWeightDraft.value = null
          return true
        } catch {
          emit('defaults-changed', false)
          emitToast({ text: uiText.balancing.saveDefaultWeightFailed, kind: 'error' })
          return true
        }
      })())
    }
    const results = await Promise.all(tasks)
    if (devs.length && results.slice(0, devs.length).some(ok => !ok)) {
      emit('weights-changed', false)
      emitToast({ text: uiText.balancing.updateWeightFailed, kind: 'error' })
    }
  } finally {
    savingWeights.value = false
  }
}

function strategyCardStyle(active) {
  return {
    padding: '16px',
    borderRadius: '12px',
    cursor: 'pointer',
    textAlign: 'left',
    fontFamily: 'inherit',
    background: active ? 'rgba(255,100,0,0.09)' : 'var(--bg-card)',
    border: `1.5px solid ${active ? '#FF6400' : 'var(--row-hover)'}`,
    display: 'flex',
    flexDirection: 'column',
    gap: '10px',
    transition: 'all 100ms',
  }
}

defineExpose({
  strategy, weightedMode, activeCard, showModes, showWeights,
  handleSelect, handleMode, onWeightInput, saveWeights, weightsDirty, weightOf, totalWeight, weightPct,
  deviceDefaults, onDefaultWeightInput,
})
</script>

<style scoped>
.weighted-mode :deep(button) { font-family: inherit !important; font-size: 14px !important; }
.weighted-mode :deep(div) { min-height: 36px; }
.weight-device { width: 220px; flex-shrink: 0; display: flex; align-items: center; gap: 8px; min-width: 0; }
.weight-share { flex: 1; display: flex; align-items: center; gap: 10px; }
.strategy-grid {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: 10px;
}
@media (max-width: 820px) {
  .strategy-grid { grid-template-columns: repeat(2, minmax(0, 1fr)); }
}
@media (max-width: 600px) {
  .strategy-grid { grid-template-columns: minmax(0, 1fr); }
  .weight-row { flex-wrap: wrap; }
  .weight-device { width: auto; flex: 1; }
  .weight-share { flex-basis: 100%; }
  .weight-row :deep(input) { font-size: 16px; }

}
</style>
