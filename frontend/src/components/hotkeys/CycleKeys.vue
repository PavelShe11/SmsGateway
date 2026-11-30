<template>
  <span ref="root" class="az-rk" style="display:inline-flex;align-items:center;gap:6px">
    <KeyHint :id="group + '.prev'"/><KeyHint :id="group + '.next'"/>
  </span>
</template>

<script setup>
import { ref } from 'vue'
import KeyHint from './KeyHint.vue'
import { useHotkey } from '../../composables/hotkeys'

const props = defineProps({
  ids:        { type: Array, required: true },
  modelValue: { type: [String, Number], required: true },
  group:      { type: String, default: 'tab' }, // tab | opt
})
const emit = defineEmits(['update:modelValue'])

const root = ref(null)
const step = d => {
  const i = props.ids.indexOf(props.modelValue)
  emit('update:modelValue', props.ids[(i + d + props.ids.length) % props.ids.length])
}
const on = () => props.ids.length > 1
useHotkey(() => props.group + '.prev', () => step(-1), { el: root, enabled: on })
useHotkey(() => props.group + '.next', () => step(1), { el: root, enabled: on })
</script>
