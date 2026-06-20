<template>
  <button
    :type="type"
    :disabled="disabled"
    :style="btnStyle"
    @mouseenter="hover = true"
    @mouseleave="hover = false"
  >
    <AppIcon v-if="icon" :name="icon" :size="iconSize" color="currentColor" :stroke="1.6"/>
    <slot/>
    <AppIcon v-if="iconRight" :name="iconRight" :size="iconSize" color="currentColor" :stroke="1.6"/>
  </button>
</template>

<script setup>
import { ref, computed } from 'vue'
import AppIcon from './AppIcon.vue'

const props = defineProps({
  variant:   { type: String, default: 'secondary' }, // primary | secondary | ghost | destructive | destructiveSolid | accentOutline | danger
  size:      { type: String, default: 'md' },        // sm | md | lg
  icon:      { type: String, default: null },
  iconRight: { type: String, default: null },
  type:      { type: String, default: 'button' },
  disabled:  { type: Boolean, default: false },
  full:      { type: Boolean, default: false },
})

const hover = ref(false)

const VARIANTS = {
  primary:          { bg: '#FFFFFF',     fg: '#111111',  border: '#FFFFFF',     hover: '#E8E8E8' },
  secondary:        { bg: 'transparent', fg: '#FFFFFF',  border: '#2E2E2E',     hover: '#242424' },
  ghost:            { bg: 'transparent', fg: '#FFFFFF',  border: 'transparent', hover: '#242424' },
  accentOutline:    { bg: 'transparent', fg: '#FF6400',  border: '#FF6400',     hover: 'rgba(255,100,0,0.08)' },
  destructive:      { bg: 'transparent', fg: '#E84040',  border: '#2E2E2E',     hover: 'rgba(232,64,64,0.08)' },
  destructiveSolid: { bg: '#E84040',     fg: '#FFFFFF',  border: '#E84040',     hover: '#F05050' },
  danger:           { bg: 'transparent', fg: '#E84040',  border: '#2E2E2E',     hover: 'rgba(232,64,64,0.08)' },
}

const SIZES = {
  sm: { h: 26, px: 10, fs: 12, ic: 12 },
  md: { h: 30, px: 12, fs: 13, ic: 14 },
  lg: { h: 38, px: 18, fs: 14, ic: 14 },
}

const iconSize = computed(() => SIZES[props.size]?.ic || 14)

const btnStyle = computed(() => {
  const v = VARIANTS[props.variant] || VARIANTS.secondary
  const s = SIZES[props.size] || SIZES.md
  return {
    height: s.h + 'px',
    padding: `0 ${s.px}px`,
    borderRadius: '8px',
    background: hover.value && !props.disabled ? v.hover : v.bg,
    color: v.fg,
    border: `1px solid ${v.border}`,
    fontFamily: 'inherit',
    fontSize: s.fs + 'px',
    fontWeight: 600,
    display: 'inline-flex',
    alignItems: 'center',
    justifyContent: 'center',
    gap: '6px',
    width: props.full ? '100%' : undefined,
    cursor: props.disabled ? 'not-allowed' : 'pointer',
    opacity: props.disabled ? 0.4 : 1,
    transition: 'background 80ms',
    whiteSpace: 'nowrap',
    flexShrink: 0,
  }
})
</script>
