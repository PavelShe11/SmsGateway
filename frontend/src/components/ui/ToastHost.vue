<template>
  <div style="position:fixed;right:16px;bottom:84px;display:flex;flex-direction:column;gap:6px;z-index:200;pointer-events:none">
    <TransitionGroup name="toast">
      <div v-for="t in toasts" :key="t.id" :style="getToastStyle(t)" class="toast-item">
        <AppIcon :name="iconFor(t.kind)" :size="14" :color="colorFor(t.kind)" style="margin-top:1px;flex-shrink:0"/>
        <span style="flex:1;white-space:pre-line;line-height:1.5">{{ t.text }}</span>
        <button class="toast-close" title="Закрыть" @click="dismiss(t.id)">
          <AppIcon name="x" :size="12" color="currentColor"/>
        </button>
      </div>
    </TransitionGroup>
  </div>
</template>

<script setup>
import { useToast } from '../../composables/useToast'
import AppIcon from './AppIcon.vue'

const { toasts, dismiss } = useToast()

const COLORS = {
  ok:    '#3ECF6A',
  warn:  '#F59E0B',
  error: '#E84040',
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
    padding: '8px 10px',
    background: '#202020',
    border: '1px solid #2E2E2E',
    borderLeft: `3px solid ${colorFor(t.kind)}`,
    borderRadius: '10px',
    fontFamily: 'inherit',
    fontSize: '12px',
    color: '#FFFFFF',
    display: 'flex',
    alignItems: 'flex-start',
    gap: '8px',
    boxShadow: '0 1px 0 rgba(0,0,0,0.4)',
    pointerEvents: 'auto',
  }
}
</script>

<style scoped>
.toast-close {
  flex-shrink: 0;
  width: 18px;
  height: 18px;
  margin: -1px -2px 0 0;
  padding: 0;
  border: none;
  border-radius: 5px;
  background: transparent;
  color: #666666;
  cursor: pointer;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  transition: background 80ms, color 80ms;
}
.toast-close:hover {
  background: #2E2E2E;
  color: #FFFFFF;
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
