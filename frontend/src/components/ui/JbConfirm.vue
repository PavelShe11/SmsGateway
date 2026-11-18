<template>
  <JbModal :open="open" :title="title" :width="420" @close="$emit('cancel')">
    <div style="padding:14px 18px;font-size:13px;color:var(--fg-muted);line-height:1.6">
      <slot>{{ body }}</slot>
    </div>
    <div style="padding:12px 18px;border-top:1px solid var(--border-sub);display:flex;gap:8px;justify-content:flex-end">
      <BaseButton variant="secondary" hotkey="esc" @click="$emit('cancel')">{{ cancelLabel }}</BaseButton>
      <BaseButton :variant="destructive ? 'destructiveSolid' : 'primary'" hotkey="ctx.primary" @click="$emit('confirm')">{{ confirmLabel }}</BaseButton>
    </div>
  </JbModal>
</template>

<script setup>
import { uiText } from '../../resources/uiText.js'
import JbModal from './JbModal.vue'
import BaseButton from './BaseButton.vue'

defineProps({
  open:         { type: Boolean, default: false },
  title:        { type: String, default: uiText.controls.confirmTitle },
  body:         { type: String, default: '' },
  confirmLabel: { type: String, default: uiText.controls.confirm },
  cancelLabel:  { type: String, default: uiText.common.cancel },
  destructive:  { type: Boolean, default: false },
})

defineEmits(['confirm', 'cancel'])
</script>
