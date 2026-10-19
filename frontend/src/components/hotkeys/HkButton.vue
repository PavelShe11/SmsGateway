<template>
  <button ref="btn" :data-hk="hk" :disabled="disabled" :title="fullTitle"><slot/></button>
</template>

<script setup>
import { ref, computed } from 'vue'
import { useHotkey, hotkeyText } from '../../composables/hotkeys'

const props = defineProps({
  hk:       { type: String, required: true },
  disabled: { type: Boolean, default: false },
  title:    { type: String, default: null },
})

const btn = ref(null)
useHotkey(() => props.hk, () => btn.value?.click(), { enabled: () => !props.disabled, el: btn })

const fullTitle = computed(() => {
  const t = hotkeyText(props.hk)
  return props.title ? (t ? `${props.title} (${t})` : props.title) : (t || undefined)
})
</script>
