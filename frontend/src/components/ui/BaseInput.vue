<template>
  <div :style="wrapStyle">
    <AppIcon v-if="icon" :name="icon" :size="14" color="var(--fg-muted)"/>
    <input
      ref="inputEl"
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
    <KeyHint v-if="hotkey && !focused && !modelValue && !disabled" :id="hotkey"/>
    <slot name="suffix"/>
  </div>
</template>

<script setup>
import { ref, computed } from 'vue'
import AppIcon from './AppIcon.vue'
import KeyHint from '../hotkeys/KeyHint.vue'
import { useHotkey } from '../../composables/hotkeys'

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
  hotkey:      { type: String, default: null },
})

defineEmits(['update:modelValue', 'enter', 'blur'])

const focused = ref(false)
const inputEl = ref(null)
useHotkey(() => props.hotkey, () => inputEl.value?.focus(), { enabled: () => !props.disabled, el: inputEl })

const wrapStyle = computed(() => ({
  height: '30px',
  display: 'inline-flex',
  alignItems: 'center',
  gap: '7px',
  padding: '0 10px',
  borderRadius: '6px',
  background: props.disabled ? 'transparent' : 'var(--bg-input)',
  border: `1px solid ${focused.value ? 'var(--accent)' : 'var(--border-str)'}`,
  width: props.full ? '100%' : undefined,
  transition: 'border-color 100ms',
  boxSizing: 'border-box',
}))

const inputStyle = computed(() => ({
  flex: 1,
  minWidth: 0,
  height: '100%',
  border: 'none',
  outline: 'none',
  background: 'transparent',
  color: 'var(--fg)',
  fontFamily: props.mono ? "'JetBrains Mono', monospace" : 'inherit',
  fontSize: '13px',
  letterSpacing: props.mono ? 0 : '-0.005em',
}))
</script>
