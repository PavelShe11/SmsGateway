<template>
  <div :style="wrapStyle">
    <AppIcon v-if="icon" :name="icon" :size="14" color="#8A9199"/>
    <input
      :value="modelValue"
      :type="type"
      :placeholder="placeholder"
      :disabled="disabled"
      :maxlength="maxlength"
      :style="inputStyle"
      @input="$emit('update:modelValue', $event.target.value)"
      @focus="focused = true"
      @blur="focused = false"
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
})

defineEmits(['update:modelValue', 'enter'])

const focused = ref(false)

const wrapStyle = computed(() => ({
  height: '28px',
  display: 'inline-flex',
  alignItems: 'center',
  gap: '6px',
  padding: '0 8px',
  borderRadius: '4px',
  background: props.disabled ? 'transparent' : '#1B1F24',
  border: `1px solid ${focused.value ? '#38BDF8' : '#3C4250'}`,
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
  color: '#DCDCDC',
  fontFamily: props.mono ? "'JetBrains Mono', monospace" : 'inherit',
  fontSize: '13px',
  letterSpacing: props.mono ? 0 : '-0.005em',
}))
</script>
