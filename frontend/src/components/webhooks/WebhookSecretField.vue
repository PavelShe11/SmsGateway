<template>
  <div style="display:flex;flex-direction:column;gap:6px">
    <div style="font-size:11px;font-weight:700;color:var(--fg-muted);text-transform:uppercase;letter-spacing:0.06em">{{ label }}</div>
    <div style="display:flex;gap:8px;align-items:stretch">
      <code style="flex:1;min-width:0;padding:8px 12px;background:var(--bg-gutter);border:1px solid var(--border-str);border-radius:8px;font-family:'JetBrains Mono',monospace;font-size:12px;color:#FF6400;word-break:break-all;line-height:1.5">{{ value }}</code>
      <BaseButton variant="secondary" icon="copy" @click="copy">Копировать</BaseButton>
    </div>
    <div v-if="hint" style="font-size:12px;color:var(--fg-muted);line-height:1.5">{{ hint }}</div>
  </div>
</template>

<script setup>
import BaseButton from '../ui/BaseButton.vue'
import { emitToast } from '../../composables/useToast'

const props = defineProps({
  label: { type: String, required: true },
  value: { type: String, default: '' },
  hint:  { type: String, default: '' },
  toast: { type: String, default: 'Скопировано' },
})

async function copy() {
  try {
    await navigator.clipboard.writeText(props.value)
    emitToast({ text: props.toast })
  } catch {
    emitToast({ text: 'Не удалось скопировать', kind: 'error' })
  }
}
</script>
