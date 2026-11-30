<template>
  <!-- Видна и на единственной странице (в макете v9 пряталась): иначе при смене фильтра таблица
       меняет высоту, useFitRows пересчитывает число строк, и страница запрашивается второй раз. -->
  <div class="pagination" style="display:flex;align-items:center;gap:6px;padding:8px 16px;border-top:1px solid var(--border-sub);background:var(--bg-card);flex-shrink:0">
    <div ref="controls" class="pagination-controls">
    <div style="display:inline-flex;gap:2px">
      <KeyHint v-if="width >= 450" id="page.prev" class="az-rk" style="align-self:center;margin-right:6px"/>
      <HkButton hk="page.prev" :title="uiText.controls.previousPage" :disabled="page <= 1" :style="navBtnStyle(page <= 1)" @click="$emit('page', page - 1)">
        <AppIcon name="chevronLeft" :size="13" color="currentColor"/>
      </HkButton>
      <template v-for="(p, i) in pages" :key="i">
        <span v-if="p === '…'" :style="ellipsisStyle">…</span>
        <button
          v-else
          :aria-current="p === page ? 'page' : undefined"
          :aria-label="uiText.controls.pageLabel(p)"
          :style="pageBtnStyle(p === page)"
          @click="$emit('page', p)"
        >{{ p }}</button>
      </template>
      <HkButton hk="page.next" :title="uiText.controls.nextPage" :disabled="page >= totalPages" :style="navBtnStyle(page >= totalPages)" @click="$emit('page', page + 1)">
        <AppIcon name="chevronRight" :size="13" color="currentColor"/>
      </HkButton>
      <KeyHint v-if="width >= 450" id="page.next" class="az-rk" style="align-self:center;margin-left:6px"/>
    </div>
    </div>
    <span class="pagination-count" style="white-space:nowrap;font-family:'JetBrains Mono',monospace;font-size:11px;color:var(--fg-muted)">
      {{ total ? `${from}–${to}` : 0 }} <span style="color:var(--fg-disabled)">{{ uiText.common.of }}</span> {{ total }}
    </span>
  </div>
</template>

<script setup>
import { uiText } from '../../resources/uiText.js'
import { computed, ref, onMounted, onBeforeUnmount } from 'vue'
import AppIcon from './AppIcon.vue'
import HkButton from '../hotkeys/HkButton.vue'
import KeyHint from '../hotkeys/KeyHint.vue'

const props = defineProps({
  page:       { type: Number, required: true },
  totalPages: { type: Number, required: true },
  total:      { type: Number, required: true },
  pageSize:   { type: Number, required: true },
})

defineEmits(['page'])

const controls = ref(null)
const width = ref(0)
// Семь номеров, два многоточия и две стрелки с промежутками; учитываем разрядность номеров.
const compact = computed(() => width.value < 7 * Math.max(26, 14 + String(props.totalPages).length * 7) + 4 * 26 + 20)
let observer
onMounted(() => {
  if (typeof ResizeObserver === 'undefined') return
  observer = new ResizeObserver(([entry]) => { width.value = entry.contentRect.width })
  observer.observe(controls.value)
})
onBeforeUnmount(() => observer?.disconnect())

const from = computed(() => (props.page - 1) * props.pageSize + 1)
const to   = computed(() => Math.min(props.page * props.pageSize, props.total))

// На узкой панели оставляем две группы; на широкой — начало, текущее окно и конец.
const pages = computed(() => {
  const total = props.totalPages
  const cur = props.page
  const keep = new Set()
  const candidates = compact.value
    ? (cur <= 3 ? [1, 2, 3, cur + 1, total] : [1, cur - 1, cur, cur + 1])
    : [1, 2, cur - 1, cur, cur + 1, total - 1, total]
  for (const n of candidates) {
    if (n >= 1 && n <= total) keep.add(n)
  }
  const sorted = [...keep].sort((a, b) => a - b)
  const out = []
  let prev = 0
  for (const n of sorted) {
    if (prev && n - prev > 1) out.push('…')
    out.push(n)
    prev = n
  }
  return out
})

function navBtnStyle(disabled) {
  return {
    width: '26px',
    height: '26px',
    border: '1px solid var(--border-str)',
    borderRadius: '6px',
    background: 'transparent',
    color: disabled ? 'var(--fg-disabled)' : 'var(--fg-muted)',
    cursor: disabled ? 'not-allowed' : 'pointer',
    display: 'inline-flex',
    alignItems: 'center',
    justifyContent: 'center',
    padding: 0,
  }
}

function pageBtnStyle(active) {
  return {
    minWidth: '26px',
    height: '26px',
    padding: '0 6px',
    border: `1px solid ${active ? 'rgba(255,100,0,0.33)' : 'var(--border-str)'}`,
    borderRadius: '6px',
    background: active ? 'rgba(255,100,0,0.08)' : 'transparent',
    color: active ? '#FF6400' : 'var(--fg-muted)',
    fontFamily: "'JetBrains Mono', monospace",
    fontSize: '11px',
    fontWeight: active ? 700 : 400,
    cursor: 'pointer',
  }
}

const ellipsisStyle = {
  width: '26px',
  height: '26px',
  display: 'inline-flex',
  alignItems: 'center',
  justifyContent: 'center',
  fontFamily: "'JetBrains Mono', monospace",
  fontSize: '11px',
  color: 'var(--fg-disabled)',
}
</script>

<style scoped>
.pagination-controls { display: flex; justify-content: flex-end; flex: 1; min-width: 0; }
.pagination-count { order: -1; }
@media (max-width: 820px) {
  .pagination { flex-direction: column; }
  .pagination-controls { width: 100%; justify-content: center; flex: none; }
  .pagination-count { order: 0; }
}
</style>
