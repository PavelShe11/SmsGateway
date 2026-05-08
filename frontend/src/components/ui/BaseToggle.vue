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
  width: '24px',
  height: '14px',
  borderRadius: '7px',
  padding: 0,
  background: props.modelValue ? '#38BDF8' : '#3C4250',
  border: 'none',
  cursor: props.disabled ? 'not-allowed' : 'pointer',
  position: 'relative',
  flexShrink: 0,
  transition: 'background 80ms',
  opacity: props.disabled ? 0.5 : 1,
}))

const dotStyle = computed(() => ({
  position: 'absolute',
  top: '2px',
  left: props.modelValue ? '12px' : '2px',
  width: '10px',
  height: '10px',
  borderRadius: '50%',
  background: '#0B1120',
  transition: 'left 100ms',
}))
</script>
