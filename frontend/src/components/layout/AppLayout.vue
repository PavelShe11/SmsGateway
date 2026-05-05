<!-- frontend/src/components/layout/AppLayout.vue -->
<template>
  <div class="app-layout">
    <AppSidebar/>
    <main class="app-layout__content">
      <RouterView/>
    </main>
  </div>
</template>

<script setup>
import AppSidebar from './AppSidebar.vue'
</script>

<style scoped>
.app-layout {
  display: flex;
  min-height: 100vh;
  background: #0f0f23;
}

.app-layout__content {
  flex: 1;
  overflow-y: auto;
}
</style>
