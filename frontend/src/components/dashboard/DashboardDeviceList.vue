<template>
  <div style="flex:1;background:#161616;border:1px solid #242424;border-radius:10px;overflow:auto">
    <template v-if="devices.length">
      <div v-for="d in devices" :key="d.device_id"
        @click="$router.push(`/devices/${d.device_id}`)"
        @mouseenter="hovered = d.device_id" @mouseleave="hovered = null"
        :style="{
          position: 'relative', padding: '8px 12px 8px 14px',
          borderBottom: '1px solid #242424',
          background: hovered === d.device_id ? '#242424' : 'transparent',
          cursor: 'pointer', display: 'flex', alignItems: 'center', gap: '10px'
        }">
        <div style="flex:1;min-width:0">
          <div style="font-size:12px;color:#FFFFFF;font-weight:500;overflow:hidden;text-overflow:ellipsis;white-space:nowrap">{{ d.name }}</div>
          <div style="font-size:10px;color:#666666;font-family:'JetBrains Mono',monospace;margin-top:2px">
            {{ d.is_online ? 'online' : 'offline' }}
            <span v-if="d.queue > 0" style="color:#F59E0B"> · {{ d.queue }} queued</span>
          </div>
        </div>
        <span :style="{
          fontFamily: '\'JetBrains Mono\', monospace', fontSize: '11px',
          color: batteryColor(d.battery),
          display: 'inline-flex', alignItems: 'center', gap: '3px'
        }">
          <AppIcon :name="d.is_charging ? 'zap' : 'battery'" :size="11" color="currentColor"/>{{ d.battery }}%
        </span>
      </div>
    </template>
    <EmptyState v-else text="// no devices bound" hint="Connect a device from the Devices tab."/>
  </div>
</template>

<script setup>
import { ref } from 'vue'
import AppIcon from '../ui/AppIcon.vue'
import EmptyState from '../ui/EmptyState.vue'

defineProps({ devices: { type: Array, required: true } })

const hovered = ref(null)

function batteryColor(b) {
  if (b == null) return '#666666'
  if (b <= 20) return '#E84040'
  if (b <= 50) return '#F59E0B'
  return '#3ECF6A'
}
</script>
