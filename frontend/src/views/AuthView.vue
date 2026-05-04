<template>
  <div class="auth-wrapper">
    <div class="card">
      <div class="card-header">
        <div class="logo">
          <span class="logo-icon">📱</span>
        </div>
        <h1 class="title">SMS Gateway</h1>
        <p class="step-label">{{ step === 'email' ? 'Вход в панель управления' : 'Подтверждение кода' }}</p>
      </div>

      <Transition name="slide" mode="out-in">
        <EmailStep
          v-if="step === 'email'"
          key="email"
          :loading="auth.loading"
          :error="auth.error"
          @submit="handleEmailSubmit"
        />
        <OtpStep
          v-else
          key="otp"
          :email="auth.email"
          :loading="auth.loading"
          :error="auth.error"
          @submit="handleOtpSubmit"
          @back="goBack"
          @resend="handleResend"
        />
      </Transition>
    </div>
  </div>
</template>

<script setup>
import { ref } from 'vue'
import { useRouter } from 'vue-router'
import { useAuthStore } from '../stores/auth'
import EmailStep from '../components/auth/EmailStep.vue'
import OtpStep from '../components/auth/OtpStep.vue'

const router = useRouter()
const auth = useAuthStore()

const step = ref('email')

async function handleEmailSubmit(email) {
  const ok = await auth.requestCode(email)
  if (ok) step.value = 'otp'
}

async function handleOtpSubmit(code) {
  const ok = await auth.confirmCode(code)
  if (ok) router.push('/')
}

async function handleResend() {
  await auth.requestCode(auth.email)
}

function goBack() {
  step.value = 'email'
  auth.error = null
}
</script>

<style scoped>
.auth-wrapper {
  width: 100%;
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 24px;
}

.card {
  background: var(--card-bg);
  border-radius: var(--card-radius);
  box-shadow: var(--card-shadow);
  width: 100%;
  max-width: 420px;
  padding: 40px 36px 32px;
  overflow: hidden;
}

.card-header {
  text-align: center;
  margin-bottom: 32px;
}

.logo {
  width: 56px;
  height: 56px;
  background: #eff6ff;
  border-radius: 14px;
  display: flex;
  align-items: center;
  justify-content: center;
  margin: 0 auto 16px;
  font-size: 28px;
}

.title {
  font-size: 22px;
  font-weight: 700;
  color: var(--text-main);
  margin-bottom: 4px;
}

.step-label {
  font-size: 14px;
  color: var(--text-muted);
}

.slide-enter-active,
.slide-leave-active {
  transition: opacity 0.2s ease, transform 0.2s ease;
}

.slide-enter-from {
  opacity: 0;
  transform: translateX(20px);
}

.slide-leave-to {
  opacity: 0;
  transform: translateX(-20px);
}
</style>
