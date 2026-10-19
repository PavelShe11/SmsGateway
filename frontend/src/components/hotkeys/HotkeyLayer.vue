<template>
  <HintOverlay v-if="hkState.hints" :hints="hkState.hints" :typed="hkState.typed"/>
  <CommandPalette v-else-if="hkState.palette" @close="closePalette"/>
</template>

<script setup>
import HintOverlay from './HintOverlay.vue'
import CommandPalette from './CommandPalette.vue'
import { hkState, useHotkey, openPalette, startHints, closePalette } from '../../composables/hotkeys'

useHotkey('palette', openPalette)
useHotkey('hints', startHints)
</script>
