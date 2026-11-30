<template>
  <span :style="{ display: 'inline-flex', alignItems: 'center', gap: '8px', position: hintLeft ? 'relative' : null }">
    <div style="display:inline-flex;border:1px solid var(--border-str);border-radius:6px;overflow:hidden;height:28px">
      <button
        v-for="(opt, i) in options"
        :key="opt.value"
        :style="getStyle(opt.value, i)"
        @click="$emit('update:modelValue', opt.value)"
      >{{ opt.label }}</button>
    </div>
    <!-- hintLeft: подсказка клавиш невидима, пока не нажат модификатор, но место занимает — у края контейнера это пустой отступ; уводим её из потока влево -->
    <CycleKeys :ids="options.map(o => o.value)" :model-value="modelValue" @update:model-value="$emit('update:modelValue', $event)"
      :style="hintLeft ? { position: 'absolute', right: '100%', marginRight: '8px', top: '50%', transform: 'translateY(-50%)' } : null"/>
  </span>
</template>

<script setup>
import CycleKeys from '../hotkeys/CycleKeys.vue'

const props = defineProps({
  modelValue: { type: String, required: true },
  options:    { type: Array, required: true },
  hintLeft:   { type: Boolean, default: false },
})

defineEmits(['update:modelValue'])

function getStyle(val, i) {
  const active = props.modelValue === val
  return {
    padding: '0 12px',
    height: '100%',
    border: 'none',
    background: active ? 'var(--bg-card)' : 'transparent',
    color: active ? 'var(--fg)' : 'var(--fg-muted)',
    fontFamily: "'JetBrains Mono', monospace",
    fontSize: '11px',
    fontWeight: active ? 700 : 400,
    cursor: 'pointer',
    borderLeft: i ? '1px solid var(--border-str)' : 'none',
    transition: 'background 100ms, color 100ms',
  }
}
</script>
