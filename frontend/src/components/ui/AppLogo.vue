<template>
  <svg :width="size" :height="size" viewBox="0 0 32 32" :aria-label="uiText.common.appName" style="display:block;flex-shrink:0">
    <rect width="32" height="32" rx="8" fill="var(--bg-card)"/>
    <circle v-for="d in dots" :key="d.k" :cx="d.cx" :cy="d.cy" r="2.8"
      :fill="d.on ? 'var(--accent)' : 'var(--border-str)'"/>
  </svg>
</template>

<script setup>
import { uiText } from '../../resources/uiText.js'
defineProps({ size: { type: Number, default: 24 } })

const ON = new Set(['0-2', '1-1', '1-2', '2-0', '2-1', '2-2'])
const dots = [0, 1, 2].flatMap(r => [0, 1, 2].map(c => ({
  k: `${r}-${c}`, cx: 7.5 + c * 8.5, cy: 7.5 + r * 8.5, on: ON.has(`${r}-${c}`),
})))
</script>
