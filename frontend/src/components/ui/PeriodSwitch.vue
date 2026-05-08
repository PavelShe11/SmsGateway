<template>
  <div style="display:inline-flex;border:1px solid #3C4250;border-radius:4px;overflow:hidden;height:24px">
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
    background: active ? '#2A2F36' : 'transparent',
    color: active ? '#DCDCDC' : '#8A9199',
    fontFamily: "'JetBrains Mono', monospace",
    fontSize: '11px',
    cursor: 'pointer',
    borderLeft: i ? '1px solid #3C4250' : 'none',
  }
}
</script>
