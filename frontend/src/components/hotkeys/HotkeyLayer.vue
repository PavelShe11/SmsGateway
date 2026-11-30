<template>
  <HintOverlay v-if="hkState.hints" :hints="hkState.hints" :typed="hkState.typed"/>
</template>

<script setup>
import HintOverlay from './HintOverlay.vue'
import { hkState, useHotkey, startHints } from '../../composables/hotkeys'

useHotkey('hints', startHints)
</script>
