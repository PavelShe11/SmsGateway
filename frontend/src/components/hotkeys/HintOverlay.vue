<template>
  <Teleport to="body">
    <div data-hk-skip style="position:fixed;inset:0;z-index:300;pointer-events:none">
      <span v-for="h in visible" :key="h.code" :style="pos(h)">
        <span style="opacity:0.45">{{ typed }}</span>{{ h.code.slice(typed.length) }}
      </span>
      <div style="position:absolute;left:50%;bottom:20px;transform:translateX(-50%);padding:8px 14px;border-radius:8px;background:var(--bg-card);box-shadow:0 8px 24px rgba(0,0,0,0.5);display:flex;gap:14px;font-family:'Manrope',system-ui,sans-serif;font-size:12px;color:var(--fg-muted);white-space:nowrap">
        <span style="color:var(--fg);font-weight:600">{{ uiText.controls.hintPrompt }}</span>
        <span><span style="font-family:'JetBrains Mono',monospace">{{ uiText.controls.backspaceKey }}</span> {{ uiText.controls.hintBack }}</span>
        <span><span style="font-family:'JetBrains Mono',monospace">{{ uiText.controls.escapeKey }}</span> {{ uiText.controls.hintCancel }}</span>
      </div>
    </div>
  </Teleport>
</template>

<script setup>
import { uiText } from '../../resources/uiText.js'
import { computed } from 'vue'

const props = defineProps({
  hints: { type: Array, required: true },
  typed: { type: String, default: '' },
})

const visible = computed(() => props.hints.filter(h => h.code.startsWith(props.typed)))

const pos = h => ({
  position: 'absolute',
  left: Math.max(2, Math.min(h.r.left + 4, innerWidth - 28)) + 'px',
  top: Math.max(2, Math.min(h.r.top + h.r.height / 2 - 9, innerHeight - 20)) + 'px',
  height: '18px', padding: '0 5px', borderRadius: '4px', background: 'var(--accent)', color: '#111',
  display: 'inline-flex', alignItems: 'center',
  fontFamily: "'JetBrains Mono', monospace", fontSize: '11px', fontWeight: 700, letterSpacing: '0.04em',
  boxShadow: '0 2px 8px rgba(0,0,0,0.5)', animation: 'az-fade 80ms ease',
})
</script>
