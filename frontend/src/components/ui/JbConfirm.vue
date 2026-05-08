<template>
  <JbModal :open="open" :title="title" :width="420" @close="$emit('cancel')">
    <div style="padding:14px;font-size:13px;color:#DCDCDC;line-height:1.5">
      <slot>{{ body }}</slot>
    </div>
    <div style="padding:10px 14px;border-top:1px solid #2B313A;display:flex;gap:8px;justify-content:flex-end">
      <BaseButton variant="secondary" @click="$emit('cancel')">{{ cancelLabel }}</BaseButton>
      <BaseButton :variant="destructive ? 'destructiveSolid' : 'primary'" @click="$emit('confirm')">{{ confirmLabel }}</BaseButton>
    </div>
  </JbModal>
</template>

<script setup>
import JbModal from './JbModal.vue'
import BaseButton from './BaseButton.vue'

defineProps({
  open:         { type: Boolean, default: false },
  title:        { type: String, default: 'Confirm' },
  body:         { type: String, default: '' },
  confirmLabel: { type: String, default: 'Confirm' },
  cancelLabel:  { type: String, default: 'Cancel' },
  destructive:  { type: Boolean, default: false },
})

defineEmits(['confirm', 'cancel'])
</script>
