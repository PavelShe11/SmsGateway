<template>
  <span v-if="chord" class="az-kh" aria-hidden="true" :style="style"><template v-for="(p, i) in parts" :key="i"><span v-if="p === '⌫'" style="font-size:16px;line-height:0;vertical-align:-1px">{{ p }}</span><template v-else>{{ p }}</template></template><span v-if="then" class="az-kh-then"> {{ then }}</span></span>
</template>

<script setup>
import { computed } from 'vue'
import { HK, IS_MAC, chordText } from '../../composables/hotkeys'

const props = defineProps({
  id:   { type: String, default: null },
  keys: { type: Array, default: null },  // произвольный аккорд, например ['↑','↓']
  tone: { type: String, default: null }, // 'light' — на белой кнопке, 'onColor' — на цветной (красной)
})

const def = computed(() => (props.id ? HK[props.id] : null))
const chord = computed(() => { const k = props.keys || def.value?.keys; return k ? chordText(k) : '' })
// ⌫ в моно-шрифте 11px выглядит крошечным пятном — рисуется крупнее остального текста
const parts = computed(() => chord.value.split(/(⌫)/).filter(Boolean))
const then = computed(() => def.value?.then)

const style = computed(() => ({
  fontFamily: "'JetBrains Mono', monospace",
  fontSize: '11px',
  fontWeight: 500,
  lineHeight: 1,
  letterSpacing: IS_MAC ? '0.04em' : 0,
  color: props.tone === 'light' ? 'rgba(17,17,17,0.45)' : props.tone === 'onColor' ? 'rgba(255,255,255,0.8)' : 'var(--fg-disabled)',
  whiteSpace: 'nowrap',
  flexShrink: 0,
}))
</script>
