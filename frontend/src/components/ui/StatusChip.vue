<template>
  <span v-if="meta" :style="dotStyle">
    <span :style="{ width: '6px', height: '6px', borderRadius: '50%', background: meta.color, flexShrink: 0 }"/>
    <span :style="{ color: meta.color, fontSize: fs + 'px', fontWeight: 600 }">{{ meta.label }}</span>
  </span>
</template>

<script setup>
import { computed } from 'vue'
import { STATUS_META } from '../../tokens.js'

const props = defineProps({
  status: { type: String, required: true },
  size:   { type: String, default: 'md' }, // sm | md
  mono:   { type: Boolean, default: false },
})

const meta = computed(() => STATUS_META[props.status] || null)

const fs = computed(() => props.size === 'sm' ? 11 : 12)

const dotStyle = computed(() => ({
  display: 'inline-flex',
  alignItems: 'center',
  gap: '6px',
}))
</script>
