<template>
  <div class="dashboard">
    <p>Dashboard — в разработке</p>
    <button @click="auth.signOut(); $router.push('/auth')">Выйти</button>
  </div>
</template>

<script setup>
import { useAuthStore } from '../stores/auth'
const auth = useAuthStore()
</script>

<style scoped>
.dashboard {
  color: white;
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 16px;
  padding: 40px;
}
</style>
