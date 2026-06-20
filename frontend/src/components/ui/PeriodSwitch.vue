<template>
  <div style="display:inline-flex;border:1px solid #2E2E2E;border-radius:8px;overflow:hidden;height:28px">
    <button
      v-for="(opt, i) in options"
      :key="opt.value"
      :style="getStyle(opt.value, i)"
      @click="$emit('update:modelValue', opt.value)"
    >{{ opt.label }}</button>
  </div>
</template>

<script setup>
const props = defineProps({
  modelValue: { type: String, required: true },
  options:    { type: Array, required: true },
})

defineEmits(['update:modelValue'])

function getStyle(val, i) {
  const active = props.modelValue === val
  return {
    padding: '0 10px',
    height: '100%',
    border: 'none',
    background: active ? '#2E2E2E' : 'transparent',
    color: active ? '#FFFFFF' : '#666666',
    fontFamily: "'JetBrains Mono', monospace",
    fontSize: '11px',
    fontWeight: active ? 600 : 400,
    cursor: 'pointer',
    borderLeft: i ? '1px solid #2E2E2E' : 'none',
    transition: 'background 100ms, color 100ms',
  }
}
</script>
