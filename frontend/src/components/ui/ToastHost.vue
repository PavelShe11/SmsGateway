<template>
  <div style="position:fixed;right:16px;bottom:84px;display:flex;flex-direction:column;gap:6px;z-index:300;pointer-events:none">
    <TransitionGroup name="toast">
      <div v-for="t in toasts" :key="t.id" :style="getToastStyle(t)" class="toast-item">
        <AppIcon :name="iconFor(t.kind)" :size="14" :color="colorFor(t.kind)" style="margin-top:1px;flex-shrink:0"/>
        <span style="flex:1;white-space:pre-line;line-height:1.5">{{ t.text }}</span>
        <button class="toast-close" :title="uiText.common.close" @click="dismiss(t.id)">
          <AppIcon name="x" :size="12" color="currentColor"/>
        </button>
      </div>
    </TransitionGroup>
  </div>
</template>

<script setup>
import { uiText } from '../../resources/uiText.js'
import { useToast } from '../../composables/useToast'
import AppIcon from './AppIcon.vue'

const { toasts, dismiss } = useToast()

const COLORS = {
  ok:    'var(--sem-success)',
  warn:  'var(--sem-warning)',
  error: 'var(--sem-error)',
}

function colorFor(kind) {
  return COLORS[kind] || COLORS.ok
}

function iconFor(kind) {
  if (kind === 'error') return 'alertTriangle'
  if (kind === 'warn')  return 'alertTriangle'
  return 'check'
}

function getToastStyle(t) {
  return {
    minWidth: '240px',
    maxWidth: '360px',
    padding: '10px 14px',
    border: '0.5px solid var(--border-str)',
    borderLeft: `3px solid ${colorFor(t.kind)}`,
    borderRadius: '4px',
    fontFamily: 'inherit',
    fontSize: '13px',
    color: 'var(--fg)',
    display: 'flex',
    alignItems: 'center',
    gap: '8px',
    boxShadow: '0 4px 20px rgba(0,0,0,0.5)',
    pointerEvents: 'auto',
  }
}
</script>

<style scoped>
.toast-item {
  background: var(--bg-card);
}

@supports ((backdrop-filter: blur(12px)) or (-webkit-backdrop-filter: blur(12px))) {
  .toast-item {
    background: color-mix(in srgb, var(--bg-card) 55%, transparent);
    -webkit-backdrop-filter: blur(12px) saturate(150%);
    backdrop-filter: blur(12px) saturate(150%);
    outline: 0.5px solid color-mix(in srgb, var(--fg) 18%, transparent);
    outline-offset: -0.5px;
  }
}

.toast-close {
  flex-shrink: 0;
  width: 18px;
  height: 18px;
  margin: -1px -2px 0 0;
  padding: 0;
  border: none;
  border-radius: 5px;
  background: transparent;
  color: var(--fg-muted);
  cursor: pointer;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  transition: background 80ms, color 80ms;
}
.toast-close:hover {
  background: var(--border-str);
  color: var(--fg);
}

.toast-enter-active,
.toast-leave-active {
  transition: transform 200ms cubic-bezier(0.2,0.7,0.3,1), opacity 180ms ease;
}
.toast-enter-from {
  opacity: 0;
  transform: translateX(20px);
}
.toast-leave-to {
  opacity: 0;
  transform: translateX(20px);
}
</style>
