<template>
  <button
    ref="btn"
    :type="type"
    :disabled="disabled"
    :style="btnStyle"
    :data-hk="hotkey || undefined"
    :title="hotkey ? hotkeyText(hotkey) : undefined"
    @mouseenter="hover = true"
    @mouseleave="hover = false"
  >
    <AppIcon v-if="icon" :name="icon" :size="iconSize" color="currentColor" :stroke="1.6"/>
    <slot/>
    <AppIcon v-if="iconRight" :name="iconRight" :size="iconSize" color="currentColor" :stroke="1.6"/>
    <KeyHint v-if="hotkey && !disabled" :id="hotkey" :tone="variant === 'primary' ? 'light' : variant === 'destructiveSolid' ? 'onColor' : null" style="margin:0 -2px 0 2px"/>
  </button>
</template>

<script setup>
import { ref, computed } from 'vue'
import AppIcon from './AppIcon.vue'
import KeyHint from '../hotkeys/KeyHint.vue'
import { useHotkey, hotkeyText } from '../../composables/hotkeys'

const props = defineProps({
  variant:   { type: String, default: 'secondary' }, // primary | secondary | ghost | destructive | destructiveSolid | accentOutline | danger
  size:      { type: String, default: 'md' },        // sm | md | lg
  icon:      { type: String, default: null },
  iconRight: { type: String, default: null },
  type:      { type: String, default: 'button' },
  disabled:  { type: Boolean, default: false },
  full:      { type: Boolean, default: false },
  hotkey:    { type: String, default: null },         // id команды из composables/hotkeys.js
})

const btn = ref(null)
useHotkey(() => props.hotkey, () => btn.value?.click(), { enabled: () => !props.disabled, el: btn })

const hover = ref(false)

const VARIANTS = {
  primary:          { bg: '#FFFFFF',          fg: '#111111',          border: '#FFFFFF',           hover: '#E8E8E8' },
  secondary:        { bg: 'transparent',      fg: 'var(--fg)',        border: 'var(--border-str)', hover: 'var(--row-hover)' },
  ghost:            { bg: 'transparent',      fg: 'var(--fg)',        border: 'transparent',       hover: 'var(--row-hover)' },
  accentOutline:    { bg: 'transparent',      fg: 'var(--accent)',    border: 'var(--accent)',     hover: 'rgba(255,100,0,0.08)' },
  destructive:      { bg: 'transparent',      fg: 'var(--sem-error)', border: 'var(--border-str)', hover: 'rgba(242,73,92,0.08)' },
  destructiveSolid: { bg: 'var(--sem-error)', fg: '#FFFFFF',          border: 'var(--sem-error)',  hover: '#F05050' },
  danger:           { bg: 'transparent',      fg: 'var(--sem-error)', border: 'var(--border-str)', hover: 'rgba(242,73,92,0.08)' },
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
    borderRadius: '6px',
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
