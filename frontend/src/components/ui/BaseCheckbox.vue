<template>
  <div :style="boxStyle" @click.stop="$emit('click')">
    <svg v-if="checked" width="9" height="7" viewBox="0 0 9 7" fill="none" style="display:block">
      <path d="M1 3.5l2.5 2.5 4.5-5" stroke="#111111" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"/>
    </svg>
    <div v-else-if="indeterminate" style="width:7px;height:1.5px;background:var(--accent);border-radius:1px"/>
  </div>
</template>

<script setup>
import { computed } from 'vue'

const props = defineProps({
  checked:       { type: Boolean, default: false },
  indeterminate: { type: Boolean, default: false },
})

defineEmits(['click'])

const boxStyle = computed(() => ({
  width: '15px',
  height: '15px',
  borderRadius: '4px',
  flexShrink: 0,
  cursor: 'pointer',
  border: `1.5px solid ${(props.checked || props.indeterminate) ? 'var(--accent)' : 'var(--border-str)'}`,
  background: props.checked ? 'var(--accent)' : 'transparent',
  display: 'flex',
  alignItems: 'center',
  justifyContent: 'center',
  transition: 'all 80ms',
  boxSizing: 'border-box',
}))
</script>
