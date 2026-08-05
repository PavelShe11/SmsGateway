<template>
  <div style="flex:1;display:flex;flex-direction:column;background:#191919;color:#FFFFFF;min-height:0">
    <div style="flex:1;overflow:auto;padding:20px;display:flex;flex-direction:column;gap:16px">

      <!-- Edge case banners -->
      <div v-if="noDevs" style="padding:11px 16px;border-radius:10px;background:rgba(232,64,64,0.08);border:1px solid rgba(232,64,64,0.25);display:flex;align-items:center;gap:10px;font-size:13px;color:#E84040">
        <AppIcon name="alertTriangle" :size="14" color="currentColor"/>
        <span><strong>Нет онлайн-устройств.</strong> Балансировщик не сможет выбрать устройство для отправки.</span>
      </div>
      <div v-else-if="singleDev" style="padding:11px 16px;border-radius:10px;background:rgba(245,158,11,0.08);border:1px solid rgba(245,158,11,0.25);display:flex;align-items:center;gap:10px;font-size:13px;color:#F59E0B">
        <AppIcon name="info" :size="14" color="currentColor"/>
        <span>Только одно устройство онлайн — балансировка не имеет эффекта.</span>
      </div>

      <!-- Strategy cards -->
      <div>
        <SectionHead italic="стратегия">Балансировка устройств</SectionHead>
        <div style="display:grid;grid-template-columns:repeat(4,1fr);gap:10px">
          <button
            v-for="s in STRATS"
            :key="s.id"
            @click="handleSelect(s.id)"
            :style="strategyCardStyle(strategy === s.id)"
          >
            <div style="display:flex;align-items:flex-start;justify-content:space-between;gap:8px">
              <AppIcon :name="s.icon" :size="18" :color="strategy === s.id ? '#FF6400' : '#666666'"/>
              <span v-if="s.hasState" style="font-size:9px;font-weight:700;letter-spacing:0.06em;text-transform:uppercase;padding:2px 7px;border-radius:4px;background:#161616;color:#666666;flex-shrink:0">state</span>
            </div>
            <div>
              <div :style="{ fontFamily: '\'JetBrains Mono\', monospace', fontSize:'13px', fontWeight:700, color: strategy === s.id ? '#FF6400' : '#FFFFFF', marginBottom:'5px' }">{{ s.label }}</div>
              <div style="font-size:12px;color:#666666;line-height:1.55;text-align:left">{{ s.desc }}</div>
            </div>
          </button>
        </div>
      </div>

      <!-- Runtime state (RR / Weighted RR) -->
      <div v-if="hasState" style="background:#202020;border:1px solid #242424;border-radius:10px;padding:16px">
        <SectionHead>
          Состояние балансировщика
          <template #right>
            <BaseButton variant="secondary" size="sm" icon="rotateCcw" @click="handleReset">Сбросить</BaseButton>
          </template>
        </SectionHead>
        <div v-if="rrState.lastDeviceId" style="display:flex;flex-direction:column;gap:8px">
          <div style="display:flex;align-items:center;gap:12px;padding:10px 12px;background:#161616;border-radius:8px">
            <code style="font-size:11px;font-weight:600;color:#666666;width:190px;flex-shrink:0;font-family:'JetBrains Mono',monospace">last_device_id</code>
            <div v-if="lastDev" style="display:flex;align-items:center;gap:8px">
              <span :style="{ width:'7px', height:'7px', borderRadius:'50%', background: lastDev.is_online ? '#3ECF6A' : '#3A3A3A', flexShrink: 0 }"/>
              <span style="font-size:13px;font-weight:600">{{ lastDev.name }}</span>
              <span style="font-family:'JetBrains Mono',monospace;font-size:11px;color:#666666">{{ lastDev.short_id }}</span>
              <span v-if="!lastDev.is_online" style="font-size:11px;color:#F59E0B">— offline, будет пропущен</span>
            </div>
            <span v-else style="font-size:13px;color:#666666">—</span>
          </div>
          <div v-if="strategy === 'weighted_rr'" style="display:flex;align-items:center;gap:12px;padding:10px 12px;background:#161616;border-radius:8px">
            <code style="font-size:11px;font-weight:600;color:#666666;width:190px;flex-shrink:0;font-family:'JetBrains Mono',monospace">current_count</code>
            <div style="display:flex;align-items:center;gap:10px;flex:1">
              <span style="font-family:'JetBrains Mono',monospace;font-size:20px;font-weight:700;line-height:1">{{ rrState.currentCount }}</span>
              <span style="font-size:12px;color:#666666">из</span>
              <span style="font-family:'JetBrains Mono',monospace;font-size:20px;font-weight:700;color:#FF6400;line-height:1">{{ lastDevWeight }}</span>
              <span style="font-size:12px;color:#666666">SMS на этом устройстве</span>
              <div style="height:4px;flex:1;background:#242424;border-radius:2px;overflow:hidden;max-width:140px">
                <div :style="{ height:'100%', background:'#FF6400', borderRadius:'2px', width: progressPct + '%', transition:'width 200ms' }"/>
              </div>
            </div>
          </div>
        </div>
        <div v-else style="font-size:13px;color:#666666;padding:4px 0">Состояние сброшено. Следующий SMS запустит цикл заново.</div>
      </div>

      <!-- Device weights (Weighted RR only) -->
      <div v-if="showWeights" style="background:#202020;border:1px solid #242424;border-radius:10px;padding:16px">
        <SectionHead>
          Веса устройств
          <template #right>
            <span style="font-size:12px;color:#666666">Сумма: <span style="font-family:'JetBrains Mono',monospace;font-weight:700;color:#FFFFFF">{{ totalWeight }}</span></span>
          </template>
        </SectionHead>
        <div style="font-size:13px;color:#666666;margin-bottom:12px">Вес = сколько SMS подряд уходит через устройство до перехода к следующему. Меняйте также в карточке устройства.</div>
        <div v-for="(d, i) in activeDevs" :key="d.device_id" :style="{ display:'flex', alignItems:'center', gap:'12px', padding:'10px 0', borderTop: i === 0 ? 'none' : '1px solid #242424' }">
          <div style="width:220px;flex-shrink:0;display:flex;align-items:center;gap:8px">
            <span :style="{ width:'7px', height:'7px', borderRadius:'50%', background: d.is_online ? '#3ECF6A' : '#3A3A3A', flexShrink:0 }"/>
            <span style="font-size:13px;font-weight:600;overflow:hidden;text-overflow:ellipsis;white-space:nowrap">{{ d.name }}</span>
            <span v-if="!d.is_online" style="font-size:11px;color:#666666;flex-shrink:0">offline</span>
          </div>
          <BaseInput
            type="number"
            mono
            :model-value="String(weightOf(d))"
            @update:modelValue="v => setWeight(d.device_id, v)"
            :style="{ width: '68px' }"
          />
          <div style="flex:1;display:flex;align-items:center;gap:10px">
            <div style="flex:1;height:6px;background:#242424;border-radius:3px;overflow:hidden">
              <div :style="{ height:'100%', width: weightPct(d) + '%', background: weightOf(d) === 0 ? '#E84040' : '#FF6400', borderRadius:'3px', transition:'width 150ms' }"/>
            </div>
            <span :style="{ fontFamily:'\'JetBrains Mono\',monospace', fontSize:'12px', fontWeight:700, color: weightOf(d) === 0 ? '#E84040' : '#666666', width:'36px', textAlign:'right', flexShrink:0 }">{{ weightPct(d) }}%</span>
            <span v-if="weightOf(d) === 0" style="font-size:11px;color:#E84040;display:inline-flex;align-items:center;gap:3px;flex-shrink:0">
              <AppIcon name="alertTriangle" :size="11" color="currentColor"/>вес 0
            </span>
          </div>
        </div>
        <div style="display:flex;justify-content:flex-end;margin-top:12px;padding-top:12px;border-top:1px solid #242424">
          <BaseButton variant="primary" size="md" @click="saveWeights">Сохранить веса</BaseButton>
        </div>
      </div>

    </div>
  </div>
</template>

<script setup>
import { ref, computed } from 'vue'
import { useDevicesStore } from '../../stores/devices'
import SectionHead from '../ui/SectionHead.vue'
import BaseButton from '../ui/BaseButton.vue'
import BaseInput from '../ui/BaseInput.vue'
import AppIcon from '../ui/AppIcon.vue'
import { emitToast } from '../../composables/useToast'

const emit = defineEmits(['changed'])

const devicesStore = useDevicesStore()

const STRATS = [
  { id: 'random',       label: 'Random',       icon: 'shuffle',   desc: 'Случайный выбор среди доступных онлайн-устройств. Состояние не нужно.',     hasState: false },
  { id: 'round_robin',  label: 'Round-Robin',  icon: 'rotateCcw', desc: 'Устройства выбираются циклически по очереди. Состояние: last_device_id.',   hasState: true  },
  { id: 'weighted_rr',  label: 'Weighted RR',  icon: 'layers',    desc: 'Round-Robin с весами — N SMS подряд до перехода к следующему устройству.',  hasState: true  },
  { id: 'least_loaded', label: 'Least Loaded', icon: 'activity',  desc: 'Выбирается устройство с наименьшим числом pending SMS. Запрос к БД.',       hasState: false },
]

const strategy = ref(localStorage.getItem('balancer.strategy') || 'random')
const deviceWeights = ref(loadWeights())
const rrState = ref({ lastDeviceId: null, currentCount: 0 })

function loadWeights() {
  try { return JSON.parse(localStorage.getItem('balancer.weights') || '{}') }
  catch { return {} }
}

const onlineDevs = computed(() => devicesStore.devices.filter(d => d.is_online && d.is_active))
const activeDevs = computed(() => devicesStore.devices.filter(d => d.is_active))
const noDevs     = computed(() => onlineDevs.value.length === 0)
const singleDev  = computed(() => onlineDevs.value.length === 1)
const hasState   = computed(() => strategy.value === 'round_robin' || strategy.value === 'weighted_rr')
const showWeights = computed(() => strategy.value === 'weighted_rr')

function weightOf(d) {
  return deviceWeights.value[d.device_id] ?? d.balancer_weight ?? 1
}
const totalWeight = computed(() => activeDevs.value.reduce((s, d) => s + weightOf(d), 0))
function weightPct(d) {
  return totalWeight.value > 0 ? Math.round((weightOf(d) / totalWeight.value) * 100) : 0
}

const lastDev = computed(() => devicesStore.devices.find(d => d.device_id === rrState.value.lastDeviceId))
const lastDevWeight = computed(() => lastDev.value ? weightOf(lastDev.value) : 1)
const progressPct = computed(() => {
  const w = lastDevWeight.value
  if (w <= 0) return 0
  return Math.min(100, (rrState.value.currentCount / w) * 100)
})

function handleSelect(id) {
  strategy.value = id
  localStorage.setItem('balancer.strategy', id)
  emit('changed', `Балансировка: ${STRATS.find(s => s.id === id)?.label}`)
}

function setWeight(deviceId, val) {
  const n = Math.max(0, parseInt(val) || 0)
  deviceWeights.value = { ...deviceWeights.value, [deviceId]: n }
}

function saveWeights() {
  localStorage.setItem('balancer.weights', JSON.stringify(deviceWeights.value))
  emitToast({ text: 'Веса сохранены' })
}

function handleReset() {
  rrState.value = { lastDeviceId: null, currentCount: 0 }
  emitToast({ text: 'Состояние балансировщика сброшено' })
}

function strategyCardStyle(active) {
  return {
    padding: '16px',
    borderRadius: '12px',
    cursor: 'pointer',
    textAlign: 'left',
    fontFamily: 'inherit',
    background: active ? 'rgba(255,100,0,0.09)' : '#202020',
    border: `1.5px solid ${active ? '#FF6400' : '#242424'}`,
    display: 'flex',
    flexDirection: 'column',
    gap: '10px',
    transition: 'all 100ms',
  }
}
</script>
