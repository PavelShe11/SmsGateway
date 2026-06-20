<template>
  <div style="flex:1;background:#161616;border:1px solid #242424;border-radius:10px;overflow:auto">
    <table v-if="recentSms.length" style="width:100%;border-collapse:collapse;font-family:inherit;font-size:12px">
      <thead>
        <tr style="background:#141414">
          <th :style="thStyle">TIME</th>
          <th :style="thStyle">DIR</th>
          <th :style="thStyle">STATUS</th>
          <th :style="thStyle">PHONE</th>
          <th :style="thStyle">TEXT</th>
        </tr>
      </thead>
      <tbody>
        <tr v-for="r in recentSms" :key="r.id"
          @mouseenter="hovered = r.id" @mouseleave="hovered = null"
          @click="$router.push('/sms')"
          :style="{ background: hovered === r.id ? '#242424' : 'transparent', cursor: 'pointer' }">
          <td :style="{ ...tdStyle, fontFamily: '\'JetBrains Mono\', monospace', fontSize: '11px', color: '#666666', whiteSpace: 'nowrap' }">{{ formatTime(r.created_at) }}</td>
          <td :style="tdStyle">
            <AppIcon :name="r.direction === 'incoming' ? 'arrowDownLeft' : 'arrowUpRight'" :size="13"
              :color="r.direction === 'incoming' ? '#60A5FA' : '#666666'"/>
          </td>
          <td :style="tdStyle">
            <span v-if="STATUS_META[r.status]" :style="{ display: 'inline-flex', alignItems: 'center', gap: '5px', color: STATUS_META[r.status].color, fontSize: '11px', fontWeight: 600 }">
              <AppIcon :name="STATUS_META[r.status].icon" :size="12" color="currentColor"/>
              {{ STATUS_META[r.status].label }}
            </span>
          </td>
          <td :style="{ ...tdStyle, fontFamily: '\'JetBrains Mono\', monospace', fontSize: '12px', color: '#FFFFFF', whiteSpace: 'nowrap' }">{{ r.phone_number }}</td>
          <td :style="{ ...tdStyle, color: '#666666', maxWidth: '240px', overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap' }">{{ r.message }}</td>
        </tr>
      </tbody>
    </table>
    <EmptyState v-else text="// no recent messages" hint="Send your first SMS from the SMS tab."/>
  </div>
</template>

<script setup>
import { ref } from 'vue'
import { STATUS_META } from '../../tokens'
import AppIcon from '../ui/AppIcon.vue'
import EmptyState from '../ui/EmptyState.vue'

defineProps({ recentSms: { type: Array, required: true } })

const hovered = ref(null)

const thStyle = {
  textAlign: 'left', padding: '6px 12px', fontSize: '10px', fontWeight: 600,
  color: '#666666', textTransform: 'uppercase', letterSpacing: '0.06em',
  borderBottom: '1px solid #242424',
}
const tdStyle = { padding: '6px 12px', borderBottom: '1px solid #242424' }

function formatTime(ts) {
  if (!ts) return '—'
  const d = new Date(typeof ts === 'number' ? ts * 1000 : ts)
  return d.toLocaleTimeString('ru-RU', { hour: '2-digit', minute: '2-digit', second: '2-digit' })
}
</script>
