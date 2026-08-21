<template>
  <div :style="wrapStyle">
    <AppIcon v-if="icon" :name="icon" :size="14" color="#666666"/>
    <input
      :value="modelValue"
      :type="type"
      :placeholder="placeholder"
      :disabled="disabled"
      :maxlength="maxlength"
      :min="min"
      :max="max"
      :style="inputStyle"
      @input="$emit('update:modelValue', $event.target.value)"
      @focus="focused = true"
      @blur="focused = false; $emit('blur', $event)"
      @keyup.enter="$emit('enter')"
    />
    <slot name="suffix"/>
  </div>
</template>

<script setup>
import { ref, computed } from 'vue'
import AppIcon from './AppIcon.vue'

const props = defineProps({
  modelValue:  { type: [String, Number], default: '' },
  placeholder: { type: String, default: '' },
  icon:        { type: String, default: null },
  type:        { type: String, default: 'text' },
  mono:        { type: Boolean, default: false },
  full:        { type: Boolean, default: false },
  disabled:    { type: Boolean, default: false },
  maxlength:   { type: Number, default: undefined },
  min:         { type: Number, default: undefined },
  max:         { type: Number, default: undefined },
})

defineEmits(['update:modelValue', 'enter', 'blur'])

const focused = ref(false)

const wrapStyle = computed(() => ({
  height: '30px',
  display: 'inline-flex',
  alignItems: 'center',
  gap: '6px',
  padding: '0 8px',
  borderRadius: '8px',
  background: props.disabled ? 'transparent' : '#202020',
  border: `1px solid ${focused.value ? '#FF6400' : '#2E2E2E'}`,
  width: props.full ? '100%' : undefined,
  transition: 'border-color 80ms',
  boxSizing: 'border-box',
}))

const inputStyle = computed(() => ({
  flex: 1,
  minWidth: 0,
  height: '100%',
  border: 'none',
  outline: 'none',
  background: 'transparent',
  color: '#FFFFFF',
  fontFamily: props.mono ? "'JetBrains Mono', monospace" : 'inherit',
  fontSize: '13px',
  letterSpacing: props.mono ? 0 : '-0.005em',
}))
</script>
