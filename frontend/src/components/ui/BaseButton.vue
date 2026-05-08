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
  primary:          { bg: '#38BDF8',     fg: '#0B1120',  border: '#38BDF8',     hover: '#5fcdfa' },
  secondary:        { bg: 'transparent', fg: '#DCDCDC',  border: '#3C4250',     hover: '#2A2F36' },
  ghost:            { bg: 'transparent', fg: '#DCDCDC',  border: 'transparent', hover: '#2A2F36' },
  accentOutline:    { bg: 'transparent', fg: '#38BDF8',  border: '#38BDF8',     hover: 'rgba(56,189,248,0.08)' },
  destructive:      { bg: 'transparent', fg: '#FF6B68',  border: '#3C4250',     hover: 'rgba(255,107,104,0.08)' },
  destructiveSolid: { bg: '#FF6B68',     fg: '#FFFFFF',  border: '#FF6B68',     hover: '#ff8784' },
  danger:           { bg: 'transparent', fg: '#FF6B68',  border: '#3C4250',     hover: 'rgba(255,107,104,0.08)' },
}

const SIZES = {
  sm: { h: 24, px: 10, fs: 12, ic: 12 },
  md: { h: 28, px: 12, fs: 13, ic: 14 },
  lg: { h: 36, px: 16, fs: 13, ic: 14 },
}

const iconSize = computed(() => SIZES[props.size]?.ic || 14)

const btnStyle = computed(() => {
  const v = VARIANTS[props.variant] || VARIANTS.secondary
  const s = SIZES[props.size] || SIZES.md
  return {
    height: s.h + 'px',
    padding: `0 ${s.px}px`,
    borderRadius: '4px',
    background: hover.value && !props.disabled ? v.hover : v.bg,
    color: v.fg,
    border: `1px solid ${v.border}`,
    fontFamily: 'inherit',
    fontSize: s.fs + 'px',
    fontWeight: props.variant === 'primary' ? 600 : 500,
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
