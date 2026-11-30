<template>
  <div ref="wrapEl" style="flex:1;min-height:220px;background:var(--bg-card);border:1px solid var(--border-sub);border-radius:10px;overflow:hidden;position:relative">
    <TransitionGroup v-if="devices.length" tag="div" v-bind="rowMotion" style="height:100%;display:flex;flex-direction:column">
      <div v-for="(d, i) in visible" :key="d.device_id" class="dashboard-device-row"
        @click="$router.push(`/devices/${d.device_id}`)"
        @mouseenter="hovered = d.device_id" @mouseleave="hovered = null"
        :style="{
          height: fit.rowH + 'px', padding: '0 14px', flexShrink: 0,
          // заполненный список добирает остаток высоты поровну, как таблица с .az-full
          flexGrow: fit.full(visible.length) ? 1 : 0,
          borderBottom: fit.full(visible.length) && i === visible.length - 1 ? 'none' : '1px solid var(--border-sub)',
          background: hovered === d.device_id ? 'var(--row-hover)' : 'transparent',
          cursor: 'pointer', display: 'flex', alignItems: 'center', gap: '10px',
        }">
        <span :style="{
          width: '7px', height: '7px', borderRadius: '50%', flexShrink: 0,
          background: !d.is_online ? 'var(--fg-disabled)' : 'var(--sem-success)',
        }"/>
        <div style="flex:1;min-width:0">
          <div style="font-size:13px;font-weight:600;color:var(--fg);overflow:hidden;text-overflow:ellipsis;white-space:nowrap">{{ d.name }}</div>
          <div style="font-size:11px;color:var(--fg-muted);font-family:'JetBrains Mono',monospace;margin-top:2px">
            <span>{{ !d.is_online ? uiText.dashboard.offlineSince(timeAgo(d.last_online_date)) : uiText.common.online }}</span>
            <span v-if="displayQueue[d.device_id] > 0" style="color:var(--sem-warning)">{{ uiText.dashboard.inQueue(displayQueue[d.device_id]) }}</span>
          </div>
        </div>
        <span :style="{ fontFamily: '\'JetBrains Mono\', monospace', fontSize: '12px', color: batteryColor(d.is_online ? d.battery : null) }">
          {{ d.is_online && d.battery != null ? uiText.common.percentage(d.battery) : uiText.common.unavailable }}
        </span>
      </div>
    </TransitionGroup>
    <EmptyState v-else :text="uiText.dashboard.noDevices" :hint="uiText.dashboard.connectDeviceHint"/>
  </div>
</template>

<script setup>
import { uiText } from '../../resources/uiText.js'
import { ref, computed, watch, onUnmounted } from 'vue'
import EmptyState from '../ui/EmptyState.vue'
import { useFitRows } from '../../composables/useFitRows'
import { useRowMotion } from '../../composables/rowMotion'

const props = defineProps({ devices: { type: Array, required: true } })

const emit = defineEmits(['fit'])

const wrapEl = ref(null)
const fit = useFitRows(wrapEl, { min: 52, max: 64 })
const visible = computed(() => props.devices.slice(0, fit.count))
const rowMotion = useRowMotion(() => visible.value.map(d => d.device_id))
const displayQueue = ref({})
const queueTimers = new Map()
watch(() => props.devices, devices => {
  const ids = new Set(devices.map(d => d.device_id))
  for (const [id, timer] of queueTimers) {
    if (!ids.has(id)) { clearTimeout(timer); queueTimers.delete(id) }
  }
  for (const id of Object.keys(displayQueue.value)) {
    if (!ids.has(id)) delete displayQueue.value[id]
  }
  for (const d of devices) {
    const id = d.device_id
    if (!(d.queue > 0)) {
      clearTimeout(queueTimers.get(id))
      queueTimers.delete(id)
      delete displayQueue.value[id]
    } else if (displayQueue.value[id] > 0) {
      displayQueue.value[id] = d.queue
    } else if (!queueTimers.has(id)) {
      queueTimers.set(id, setTimeout(() => {
        queueTimers.delete(id)
        const current = props.devices.find(item => item.device_id === id)
        if (current?.queue > 0) displayQueue.value[id] = current.queue
      }, 400))
    }
  }
}, { immediate: true, deep: true })
onUnmounted(() => { for (const timer of queueTimers.values()) clearTimeout(timer) })

// Сколько телефонов влезает: дашборд запрашивает ровно столько. Только при смене — скрытый
// экземпляр (мобильная раскладка на десктопе и наоборот) не замеряется и молчит.
watch(() => fit.count, n => emit('fit', n))

const hovered = ref(null)

function batteryColor(b) {
  if (b == null) return 'var(--fg-muted)'
  if (b <= 20) return 'var(--sem-error)'
  if (b <= 50) return 'var(--sem-warning)'
  return 'var(--sem-success)'
}

function timeAgo(ts) {
  if (!ts) return uiText.dashboard.neverConnected
  const sec = Math.floor(Date.now() / 1000) - ts
  if (sec < 60) return uiText.common.justNow
  if (sec < 3600) return uiText.common.minutesAgo(Math.floor(sec / 60))
  if (sec < 86400) return uiText.common.hoursAgo(Math.floor(sec / 3600))
  return uiText.common.daysAgo(Math.floor(sec / 86400))
}
</script>
