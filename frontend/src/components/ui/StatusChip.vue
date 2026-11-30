<template>
  <span v-if="meta" :style="dotStyle">
    <AppIcon :name="meta.icon" :size="fs + 1" :color="meta.color" aria-hidden="true"/>
    <span :style="{ color: meta.color, fontSize: fs + 'px', fontWeight: 600 }">{{ meta.label }}</span>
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

const fs = computed(() => props.size === 'sm' ? 11 : 12)

const dotStyle = computed(() => ({
  display: 'inline-flex',
  alignItems: 'center',
  gap: '6px',
}))
</script>
