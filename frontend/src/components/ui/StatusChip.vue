<template>
  <span v-if="meta" :style="chipStyle">
    <AppIcon :name="meta.icon" :size="iconSize" color="currentColor" :stroke="1.6"/>
    {{ meta.label }}
  </span>
</template>

<script setup>
import { computed } from 'vue'
import { STATUS_META } from '../../tokens.js'
import AppIcon from './AppIcon.vue'

const props = defineProps({
  status: { type: String, required: true },
  size:   { type: String, default: 'md' }, // sm | md
  mono:   { type: Boolean, default: false },
})

const meta = computed(() => STATUS_META[props.status] || null)

const SIZES = {
  sm: { h: 18, px: 6, fs: 11, ic: 11 },
  md: { h: 20, px: 8, fs: 12, ic: 12 },
}

const iconSize = computed(() => SIZES[props.size]?.ic || 12)

const chipStyle = computed(() => {
  const m = meta.value
  if (!m) return {}
  const s = SIZES[props.size] || SIZES.md
  return {
    display: 'inline-flex',
    alignItems: 'center',
    gap: '4px',
    height: s.h + 'px',
    padding: `0 ${s.px}px`,
    borderRadius: '3px',
    border: `1px solid ${m.color}55`,
    background: `${m.color}14`,
    color: m.color,
    fontFamily: props.mono ? "'JetBrains Mono', monospace" : 'inherit',
    fontSize: s.fs + 'px',
    fontWeight: 600,
    letterSpacing: '0.01em',
    whiteSpace: 'nowrap',
  }
})
</script>
