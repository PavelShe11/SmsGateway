<template>
  <div style="flex:1;background:var(--bg-card);border:1px solid var(--border-sub);border-radius:10px;overflow:auto">
    <template v-if="devices.length">
      <div v-for="d in devices" :key="d.device_id"
        @click="$router.push(`/devices/${d.device_id}`)"
        @mouseenter="hovered = d.device_id" @mouseleave="hovered = null"
        :style="{
          padding: '10px 14px',
          borderBottom: '1px solid var(--border-sub)',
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
    </template>
    <EmptyState v-else text="// no devices bound" hint="Connect a device from the Devices tab."/>
  </div>
</template>

<script setup>
import { ref } from 'vue'
import EmptyState from '../ui/EmptyState.vue'

defineProps({ devices: { type: Array, required: true } })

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
