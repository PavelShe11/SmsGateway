<template>
  <div ref="wrapEl" style="flex:1;min-width:0;min-height:220px;background:var(--bg-card);border:1px solid var(--border-sub);border-radius:10px;overflow-x:auto;overflow-y:hidden">
    <table v-if="recentSms.length" :class="['az-fit', { 'az-full': fit.full(visibleSms.length) }]" :style="{ '--row-h': fit.rowH + 'px' }" style="width:100%;min-width:580px;border-collapse:collapse;font-family:inherit;font-size:12px">
      <thead>
        <tr style="background:var(--bg-gutter)">
          <th :style="thStyle">{{ uiText.common.statusTime }}</th>
          <th :style="thStyle">{{ uiText.common.directionShort }}</th>
          <th :style="thStyle">{{ uiText.common.status }}</th>
          <th :style="thStyle">{{ uiText.common.phone }}</th>
          <th :style="thStyle">{{ uiText.common.device }}</th>
          <th :style="{ ...thStyle, minWidth: '60px' }">{{ uiText.common.messageText }}</th>
        </tr>
      </thead>
      <TransitionGroup tag="tbody" v-bind="rowMotion">
        <tr v-for="r in visibleSms" :key="r.id" v-flash
          @mouseenter="hovered = r.id" @mouseleave="hovered = null"
          @click="$emit('open', r)"
          :style="{ background: hovered === r.id ? 'var(--row-hover)' : 'transparent', cursor: 'pointer' }">
          <td :style="{ ...tdStyle, fontFamily: '\'JetBrains Mono\', monospace', fontSize: '11px', color: 'var(--fg-muted)', whiteSpace: 'nowrap' }">{{ formatTime(r.status_at) }}</td>
          <td :style="tdStyle">
            <AppIcon :name="r.direction === 'incoming' ? 'arrowDownLeft' : 'arrowUpRight'" :size="13"
              :color="r.direction === 'incoming' ? 'var(--sem-info)' : 'var(--fg-muted)'"/>
          </td>
          <td :style="tdStyle">
            <span v-if="STATUS_META[r.status]" :style="{ display: 'inline-flex', alignItems: 'center', gap: '5px', color: STATUS_META[r.status].color, fontSize: '11px', fontWeight: 600 }">
              <AppIcon :name="STATUS_META[r.status].icon" :size="12" color="currentColor"/>
              {{ STATUS_META[r.status].label }}
            </span>
          </td>
          <td :style="{ ...tdStyle, fontFamily: '\'JetBrains Mono\', monospace', fontSize: '12px', color: 'var(--fg)', whiteSpace: 'nowrap' }">{{ r.correspondent_phone_number }}</td>
          <td :style="tdStyle">
            <button v-if="deviceId(r)" :style="deviceLinkStyle" @click.stop="$router.push('/devices/' + deviceId(r))">{{ deviceName(r) || deviceId(r).slice(0, 8) }}</button>
          </td>
          <td class="az-flex" :style="{ ...tdStyle, color: 'var(--fg-muted)' }">{{ r.message }}</td>
        </tr>
      </TransitionGroup>
    </table>
    <EmptyState v-else :text="uiText.dashboard.noRecentSms" :hint="uiText.dashboard.sendFirstSmsHint"/>
  </div>
</template>

<script setup>
import { uiText } from '../../resources/uiText.js'
import { ref, computed } from 'vue'
import { useFitRows } from '../../composables/useFitRows'
import { useRowMotion, vFlash } from '../../composables/rowMotion'
import { STATUS_META } from '../../tokens'
import AppIcon from '../ui/AppIcon.vue'
import EmptyState from '../ui/EmptyState.vue'
import { thStyle, tdStyle } from '../ui/tableStyles'

const props = defineProps({ recentSms: { type: Array, required: true }, devices: { type: Array, default: () => [] } })
defineEmits(['open'])

const hovered = ref(null)

const wrapEl = ref(null)
const fit = useFitRows(wrapEl)
const visibleSms = computed(() => props.recentSms.slice(0, fit.count))
const rowMotion = useRowMotion(() => visibleSms.value.map(r => r.id))

const deviceLinkStyle = {
  background: 'transparent', border: 'none', padding: 0, cursor: 'pointer',
  color: 'var(--accent)', fontSize: '12px', fontFamily: 'inherit', whiteSpace: 'nowrap',
}
const deviceId = r => r.device_took_id || r.requested_device_id || ''
function deviceName(r) {
  return r.device_took_name || props.devices.find(d => d.device_id === deviceId(r))?.name || ''
}

function formatTime(ts) {
  if (!ts) return uiText.common.unavailable
  const d = new Date(typeof ts === 'number' ? ts * 1000 : ts)
  return d.toLocaleTimeString('ru-RU', { hour: '2-digit', minute: '2-digit', second: '2-digit' })
}
</script>
