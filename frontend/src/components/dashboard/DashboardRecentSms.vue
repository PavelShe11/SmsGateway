<template>
  <div ref="wrapEl" style="flex:1;background:#202020;border:1px solid #242424;border-radius:10px;overflow:hidden">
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
        <tr v-for="r in visibleSms" :key="r.id"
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
          <td :style="{ ...tdStyle, fontFamily: '\'JetBrains Mono\', monospace', fontSize: '12px', color: '#FFFFFF', whiteSpace: 'nowrap' }">{{ r.correspondent_phone_number }}</td>
          <td :style="{ ...tdStyle, color: '#666666', maxWidth: '240px', overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap' }">{{ r.message }}</td>
        </tr>
      </tbody>
    </table>
    <EmptyState v-else text="// no recent messages" hint="Send your first SMS from the SMS tab."/>
  </div>
</template>

<script setup>
import { ref, computed, onMounted, onBeforeUnmount, nextTick, watch } from 'vue'
import { STATUS_META } from '../../tokens'
import AppIcon from '../ui/AppIcon.vue'
import EmptyState from '../ui/EmptyState.vue'

const props = defineProps({ recentSms: { type: Array, required: true } })

const hovered = ref(null)

// Строк не всегда хватает на всю высоту панели, а обрезанная по overflow:hidden
// последняя строка выглядит ещё хуже — поэтому рендерим всё, замеряем реальное
// переполнение (scrollHeight > clientHeight) и убираем по одной строке, пока
// не перестанет переполняться. Эмпирически, а не по формуле — метрики шрифта
// и border-collapse в разных колонках предсказать точнее не выйдет.
const wrapEl = ref(null)
const visibleCount = ref(props.recentSms.length)
const visibleSms = computed(() => props.recentSms.slice(0, visibleCount.value))

let ro
let recalcScheduled = false
async function recalc() {
  if (recalcScheduled) return
  recalcScheduled = true
  const wrap = wrapEl.value
  visibleCount.value = props.recentSms.length
  await nextTick()
  while (wrap && visibleCount.value > 0 && wrap.scrollHeight > wrap.clientHeight) {
    visibleCount.value--
    await nextTick()
  }
  recalcScheduled = false
}

onMounted(() => {
  recalc()
  ro = new ResizeObserver(recalc)
  ro.observe(wrapEl.value)
})
onBeforeUnmount(() => ro?.disconnect())
watch(() => props.recentSms, recalc)

const thStyle = {
  textAlign: 'left', padding: '6px 12px', fontSize: '10px', fontWeight: 600,
  color: '#666666', textTransform: 'uppercase', letterSpacing: '0.06em',
  borderBottom: '1px solid #242424',
}
const tdStyle = { padding: '6px 12px', borderTop: '1px solid #242424' }

function formatTime(ts) {
  if (!ts) return '—'
  const d = new Date(typeof ts === 'number' ? ts * 1000 : ts)
  return d.toLocaleTimeString('ru-RU', { hour: '2-digit', minute: '2-digit', second: '2-digit' })
}
</script>
