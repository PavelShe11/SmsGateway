<template>
  <button data-hk-skip :title="hotkeyTitle('Команды и поиск', 'palette')" :style="style"
    @click="openPalette" @mouseenter="hov = true" @mouseleave="hov = false">
    <AppIcon name="search" :size="13" color="currentColor"/>
    <span :style="{ color: hov ? 'var(--fg)' : 'var(--fg-muted)', minWidth: '96px', textAlign: 'left' }">Команды</span>
    <KeyHint id="palette"/>
  </button>
</template>

<script setup>
import { ref, computed } from 'vue'
import AppIcon from '../ui/AppIcon.vue'
import KeyHint from './KeyHint.vue'
import { openPalette, hotkeyTitle } from '../../composables/hotkeys'

const hov = ref(false)
const style = computed(() => ({
  height: '30px', padding: '0 10px', display: 'inline-flex', alignItems: 'center', gap: '8px',
  borderRadius: '6px', cursor: 'pointer', flexShrink: 0,
  border: `1px solid ${hov.value ? '#4C525E' : 'var(--border-str)'}`,
  background: hov.value ? 'var(--row-hover)' : 'var(--bg-input)',
  color: 'var(--fg-muted)', fontFamily: 'inherit', fontSize: '12.5px', fontWeight: 500,
  transition: 'background 80ms, border-color 80ms',
}))
</script>
