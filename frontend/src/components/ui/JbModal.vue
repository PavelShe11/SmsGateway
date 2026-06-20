<template>
  <div v-if="open" :style="overlayStyle" @click.self="$emit('close')">
    <div :style="modalStyle" @click.stop>
      <div v-if="title" style="padding:10px 14px;border-bottom:1px solid #242424;display:flex;align-items:center;justify-content:space-between;font-size:13px;font-weight:600;color:#FFFFFF">
        <span>{{ title }}</span>
        <button @click="$emit('close')" style="border:none;background:transparent;color:#8A9199;cursor:pointer;padding:4px;border-radius:3px;display:inline-flex">
          <AppIcon name="x" :size="14" color="currentColor"/>
        </button>
      </div>
      <slot/>
    </div>
  </div>
</template>

<script setup>
import { computed } from 'vue'
import AppIcon from './AppIcon.vue'

const props = defineProps({
  open:  { type: Boolean, default: false },
  title: { type: String, default: null },
  width: { type: [Number, String], default: 480 },
})

defineEmits(['close'])

const overlayStyle = {
  position: 'fixed',
  inset: 0,
  background: 'rgba(0,0,0,0.6)',
  zIndex: 80,
  display: 'flex',
  alignItems: 'center',
  justifyContent: 'center',
}

const modalStyle = computed(() => ({
  width: typeof props.width === 'number' ? props.width + 'px' : props.width,
  maxWidth: '90vw',
  background: '#202020',
  border: '1px solid #2E2E2E',
  borderRadius: '14px',
  boxShadow: '0 10px 40px rgba(0,0,0,0.5)',
}))
</script>
