<template>
  <div v-if="auth.sessionRetrying && !auth.sessionReady"
    style="height:100%;display:flex;align-items:center;justify-content:center;font-family:'JetBrains Mono',monospace;color:var(--fg-muted)">
    <div style="display:flex;flex-direction:column;gap:6px">
      <div style="font-size:13px;color:var(--fg)">// нет соединения с сервером</div>
      <div style="font-size:12px">Панель откроется, когда сервер ответит.</div>
    </div>
  </div>
  <RouterView v-else />
  <HotkeyLayer/>
</template>

<script setup>
import { useAuthStore } from './stores/auth'
import HotkeyLayer from './components/hotkeys/HotkeyLayer.vue'

const auth = useAuthStore()
</script>
