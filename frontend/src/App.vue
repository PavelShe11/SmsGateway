<template>
  <div v-if="serverUnreachable && !auth.sessionReady"
    style="height:100%;display:flex;align-items:center;justify-content:center;font-family:'JetBrains Mono',monospace;color:#666666">
    <div style="display:flex;flex-direction:column;gap:6px">
      <div style="font-size:13px;color:#DCDCDC">// нет соединения с сервером</div>
      <div style="font-size:12px">Панель откроется, когда сервер ответит.</div>
    </div>
  </div>
  <RouterView v-else />
</template>

<script setup>
import { useAuthStore } from './stores/auth'
import { serverUnreachable } from './api/client'

const auth = useAuthStore()
</script>
