<template>
  <div v-if="totalPages > 1" style="display:flex;align-items:center;gap:6px;padding:7px 16px;border-top:1px solid #242424;background:#191919;flex-shrink:0">
    <span style="font-family:'JetBrains Mono',monospace;font-size:11px;color:#666666">
      {{ from }}–{{ to }} <span style="color:#3A3A3A">из</span> {{ total }}
    </span>
    <span style="flex:1"/>
    <div style="display:inline-flex;gap:2px">
      <button
        :disabled="page <= 1"
        :style="navBtnStyle(page <= 1)"
        @click="$emit('page', page - 1)"
      >
        <AppIcon name="chevronLeft" :size="13" color="currentColor"/>
      </button>
      <template v-for="(p, i) in pages" :key="i">
        <span v-if="p === '…'" :style="ellipsisStyle">…</span>
        <button
          v-else
          :style="pageBtnStyle(p === page)"
          @click="$emit('page', p)"
        >{{ p }}</button>
      </template>
      <button
        :disabled="page >= totalPages"
        :style="navBtnStyle(page >= totalPages)"
        @click="$emit('page', page + 1)"
      >
        <AppIcon name="chevronRight" :size="13" color="currentColor"/>
      </button>
    </div>
  </div>
</template>

<script setup>
import { computed } from 'vue'
import AppIcon from './AppIcon.vue'

const props = defineProps({
  page:       { type: Number, required: true },
  totalPages: { type: Number, required: true },
  total:      { type: Number, required: true },
  pageSize:   { type: Number, required: true },
})

defineEmits(['page'])

const from = computed(() => (props.page - 1) * props.pageSize + 1)
const to   = computed(() => Math.min(props.page * props.pageSize, props.total))

// Первые 2 страницы, троеточие, окно из 3 вокруг текущей (пред./тек./след.),
// троеточие, последние 2 страницы — с автосхлопыванием троеточий, когда
// группы соприкасаются или накладываются друг на друга.
const pages = computed(() => {
  const total = props.totalPages
  const cur = props.page
  const keep = new Set()
  for (const n of [1, 2, cur - 1, cur, cur + 1, total - 1, total]) {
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
    border: '1px solid #2E2E2E',
    borderRadius: '6px',
    background: 'transparent',
    color: disabled ? '#3A3A3A' : '#666666',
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
    border: `1px solid ${active ? 'rgba(255,100,0,0.33)' : '#2E2E2E'}`,
    borderRadius: '6px',
    background: active ? 'rgba(255,100,0,0.08)' : 'transparent',
    color: active ? '#FF6400' : '#666666',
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
  color: '#3A3A3A',
}
</script>
