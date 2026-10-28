<template>
  <div ref="wrapEl" style="flex:1;min-height:220px;background:var(--bg-card);border:1px solid var(--border-sub);border-radius:10px;overflow:hidden">
    <TransitionGroup v-if="devices.length" tag="div" name="az-dash-dev" move-class="az-row-move" style="height:100%;display:flex;flex-direction:column">
      <div v-for="(d, i) in visible" :key="d.device_id"
        @click="$router.push(`/devices/${d.device_id}`)"
        @mouseenter="hovered = d.device_id" @mouseleave="hovered = null"
        :style="{
          height: fit.rowH + 'px', padding: '0 14px', flexShrink: 0,
          // заполненный список добирает остаток высоты поровну, как таблица с .az-full
          flexGrow: fit.full(visible.length) ? 1 : 0,
          borderBottom: fit.full(visible.length) && i === visible.length - 1 ? 'none' : '1px solid var(--border-sub)',
          background: hovered === d.device_id ? 'var(--row-hover)' : 'transparent',
          cursor: 'pointer', display: 'flex', alignItems: 'center', gap: '10px',
          transition: 'background 80ms',
        }">
        <span :style="{
          width: '7px', height: '7px', borderRadius: '50%', flexShrink: 0,
          background: d.is_online ? 'var(--sem-success)' : 'var(--fg-disabled)',
        }"/>
        <div style="flex:1;min-width:0">
          <div style="font-size:13px;font-weight:600;color:var(--fg);overflow:hidden;text-overflow:ellipsis;white-space:nowrap">{{ d.name }}</div>
          <div style="font-size:11px;color:var(--fg-muted);font-family:'JetBrains Mono',monospace;margin-top:2px">
            <span>{{ d.is_online ? 'online' : `offline · ${timeAgo(d.last_online_date)}` }}</span>
            <span v-if="d.queue > 0" style="color:var(--sem-warning)"> · {{ d.queue }} queued</span>
          </div>
        </div>
        <span :style="{ fontFamily: '\'JetBrains Mono\', monospace', fontSize: '12px', color: batteryColor(d.is_online ? d.battery : null) }">
          {{ d.is_online && d.battery != null ? `${d.battery}%` : '—' }}
        </span>
      </div>
    </TransitionGroup>
    <EmptyState v-else text="// no devices bound" hint="Connect a device from the Devices tab."/>
  </div>
</template>

<script setup>
import { ref, computed, watch } from 'vue'
import EmptyState from '../ui/EmptyState.vue'
import { useFitRows } from '../../composables/useFitRows'

const props = defineProps({ devices: { type: Array, required: true } })

const emit = defineEmits(['fit'])

const wrapEl = ref(null)
const fit = useFitRows(wrapEl, { min: 52, max: 64 })
const visible = computed(() => props.devices.slice(0, fit.count))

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
  if (!ts) return 'never'
  const sec = Math.floor(Date.now() / 1000) - ts
  if (sec < 60) return 'just now'
  if (sec < 3600) return `${Math.floor(sec / 60)} min ago`
  if (sec < 86400) return `${Math.floor(sec / 3600)} h ago`
  return `${Math.floor(sec / 86400)} days ago`
}
</script>
