<template>
  <Teleport to="body">
    <div v-if="open" :style="overlayStyle" @click.self="$emit('close')">
      <div :style="modalStyle" data-hk-layer="modal" @click.stop>
        <div v-if="title" style="padding:14px 18px;border-bottom:1px solid var(--border-sub);display:flex;align-items:center;justify-content:space-between;font-size:14px;font-weight:700;color:var(--fg)">
          <span style="display:flex;align-items:center;gap:8px"><slot name="header-start"/>{{ title }}</span>
          <span style="display:inline-flex;align-items:center;gap:6px">
            <KeyHint id="esc"/>
            <button :title="uiText.common.closeWithEscape" @click="$emit('close')" style="border:none;background:transparent;color:var(--fg-muted);cursor:pointer;padding:4px;border-radius:6px;display:inline-flex">
              <AppIcon name="x" :size="16" color="currentColor"/>
            </button>
          </span>
        </div>
        <slot/>
      </div>
    </div>
  </Teleport>
</template>

<script setup>
import { uiText } from '../../resources/uiText.js'
import { computed, toRef } from 'vue'
import AppIcon from './AppIcon.vue'
import KeyHint from '../hotkeys/KeyHint.vue'
import { useEscLayer } from '../../composables/hotkeys'

const props = defineProps({
  open:  { type: Boolean, default: false },
  title: { type: String, default: null },
  width: { type: [Number, String], default: 480 },
})

const emit = defineEmits(['close'])
useEscLayer(toRef(props, 'open'), () => emit('close'), { modal: true })

const overlayStyle = {
  position: 'fixed',
  inset: 0,
  background: 'rgba(0,0,0,0.7)',
  zIndex: 100,
  display: 'flex',
  alignItems: 'center',
  justifyContent: 'center',
}

const modalStyle = computed(() => ({
  zoom: 'var(--app-scale)',
  width: typeof props.width === 'number' ? props.width + 'px' : props.width,
  maxWidth: 'calc(90vw / var(--app-scale))',
  background: 'var(--bg-card)',
  border: '1px solid var(--border-str)',
  borderRadius: '12px',
  boxShadow: '0 20px 60px rgba(0,0,0,0.6)',
  overflow: 'hidden',
  animation: 'az-pop 140ms ease',
}))
</script>
