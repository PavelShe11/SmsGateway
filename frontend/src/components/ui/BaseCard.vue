<template>
  <div :style="cardStyle">
    <slot/>
  </div>
</template>

<script setup>
import { computed } from 'vue'

const props = defineProps({
  padding: { type: [Number, String], default: 12 },
})

const cardStyle = computed(() => ({
  background: '#1E293B',
  border: '1px solid #2B313A',
  borderRadius: '4px',
  padding: typeof props.padding === 'number' ? `${props.padding}px` : props.padding,
}))
</script>
