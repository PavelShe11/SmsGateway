<template>
  <RouterView v-if="!initializing" />
  <div v-else class="splash"></div>
</template>

<script setup>
import { ref, onMounted } from 'vue'
import { useAuthStore } from './stores/auth'

const auth = useAuthStore()
const initializing = ref(true)

onMounted(async () => {
  await auth.initSession()
  initializing.value = false
})
</script>

<style scoped>
.splash {
  min-height: 100vh;
  background: linear-gradient(135deg, #1e293b, #312e81);
}
</style>
