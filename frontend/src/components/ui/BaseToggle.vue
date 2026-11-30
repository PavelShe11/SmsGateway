<template>
  <button
    role="switch"
    :aria-checked="modelValue"
    :disabled="disabled"
    :style="btnStyle"
    @click="!disabled && $emit('update:modelValue', !modelValue)"
  >
    <span :style="dotStyle"/>
  </button>
</template>

<script setup>
import { computed } from 'vue'

const props = defineProps({
  modelValue: { type: Boolean, default: false },
  disabled:   { type: Boolean, default: false },
})

defineEmits(['update:modelValue'])

const btnStyle = computed(() => ({
  width: '36px',
  height: '20px',
  borderRadius: '10px',
  padding: 0,
  background: props.modelValue ? 'var(--accent)' : 'var(--border-str)',
  border: 'none',
  cursor: props.disabled ? 'not-allowed' : 'pointer',
  position: 'relative',
  flexShrink: 0,
  transition: 'background 120ms',
  opacity: props.disabled ? 0.45 : 1,
}))

const dotStyle = computed(() => ({
  position: 'absolute',
  top: '3px',
  left: props.modelValue ? '19px' : '3px',
  width: '14px',
  height: '14px',
  borderRadius: '50%',
  background: '#FFFFFF',
  boxShadow: '0 1px 3px rgba(0,0,0,0.3)',
  transition: 'left 120ms',
}))
</script>
