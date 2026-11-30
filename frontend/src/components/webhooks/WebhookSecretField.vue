<template>
  <div style="display:flex;flex-direction:column;gap:6px">
    <div style="font-size:11px;font-weight:700;color:var(--fg-muted);text-transform:uppercase;letter-spacing:0.06em">{{ label }}</div>
    <div style="display:flex;flex-direction:column;gap:10px;padding:10px 12px;background:var(--bg-gutter);border:1px solid var(--border-str);border-radius:8px">
      <code style="min-width:0;font-family:'JetBrains Mono',monospace;font-size:12px;color:#FF6400;word-break:break-all;line-height:1.5">{{ value }}</code>
      <BaseButton variant="secondary" icon="copy" style="width:100%;justify-content:center" @click="copy">{{ uiText.common.copy }}</BaseButton>
    </div>
    <div v-if="hint" style="font-size:12px;color:var(--fg-muted);line-height:1.5">{{ hint }}</div>
  </div>
</template>

<script setup>
import { uiText } from '../../resources/uiText.js'
import BaseButton from '../ui/BaseButton.vue'
import { emitToast } from '../../composables/useToast'

const props = defineProps({
  label: { type: String, required: true },
  value: { type: String, default: '' },
  hint:  { type: String, default: '' },
  toast: { type: String, default: uiText.common.copied },
})

async function copy() {
  try {
    await navigator.clipboard.writeText(props.value)
    emitToast({ text: props.toast })
  } catch {
    emitToast({ text: uiText.webhooks.copyFailed, kind: 'error' })
  }
}
</script>
