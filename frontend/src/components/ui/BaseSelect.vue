<template>
  <label :style="wrapStyle">
    <select
      :value="modelValue"
      :disabled="disabled"
      :style="selectStyle"
      @change="$emit('update:modelValue', $event.target.value)"
      @focus="focused = true"
      @blur="focused = false"
    >
      <option v-if="placeholder" value="" disabled :selected="!modelValue">{{ placeholder }}</option>
      <option v-for="opt in options" :key="opt.value ?? opt" :value="opt.value ?? opt">
        {{ opt.label ?? opt }}
      </option>
    </select>
    <AppIcon name="chevronDown" :size="12" color="#666666" :style="{ position: 'absolute', right: '8px', pointerEvents: 'none' }"/>
  </label>
</template>

<script setup>
import { ref, computed } from 'vue'
import AppIcon from './AppIcon.vue'

const props = defineProps({
  modelValue:  { type: [String, Number], default: '' },
  options:     { type: Array, default: () => [] },
  placeholder: { type: String, default: null },
  full:        { type: Boolean, default: false },
  width:       { type: String, default: 'auto' },
  disabled:    { type: Boolean, default: false },
})

defineEmits(['update:modelValue'])

const focused = ref(false)

const wrapStyle = computed(() => ({
  position: 'relative',
  height: '30px',
  display: 'inline-flex',
  alignItems: 'center',
  borderRadius: '8px',
  background: '#202020',
  border: `1px solid ${focused.value ? '#FF6400' : '#2E2E2E'}`,
  width: props.full ? '100%' : props.width,
  cursor: props.disabled ? 'not-allowed' : 'pointer',
  opacity: props.disabled ? 0.5 : 1,
  transition: 'border-color 80ms',
  boxSizing: 'border-box',
}))

const selectStyle = {
  flex: 1,
  width: '100%',
  height: '100%',
  border: 'none',
  outline: 'none',
  background: 'transparent',
  color: '#FFFFFF',
  fontFamily: 'inherit',
  fontSize: '13px',
  fontWeight: 500,
  appearance: 'none',
  padding: '0 22px 0 8px',
  cursor: 'inherit',
}
</script>
