<template>
  <div style="width:100%;height:100%;background:#191919;color:#FFFFFF;display:flex;align-items:center;justify-content:center;font-family:'Manrope',system-ui,sans-serif">
    <div style="background:#202020;border:1px solid #2E2E2E;border-radius:16px;padding:28px 28px 24px;width:100%;max-width:400px;box-sizing:border-box;box-shadow:0 20px 60px rgba(0,0,0,0.6)">

      <!-- Logo -->
      <div style="display:flex;align-items:center;gap:8px;margin-bottom:24px">
        <div style="width:28px;height:28px;border-radius:8px;background:#FF6400;display:flex;align-items:center;justify-content:center">
          <AppIcon name="messageSquare" :size="15" color="#FFFFFF" :stroke="1.8"/>
        </div>
        <span style="font-size:14px;font-weight:800;color:#FFFFFF">SMS Gateway</span>
      </div>

      <!-- Subtitle two-line aeza style -->
      <div style="font-size:11px;font-style:italic;color:#666666;margin-bottom:4px">панель управления</div>
      <div style="font-size:22px;font-weight:900;color:#FFFFFF;letter-spacing:-0.02em;margin-bottom:6px">
        {{ step === 'email' ? 'Войти в систему' : 'Введите код' }}
      </div>
      <div style="font-size:13px;color:#666666;line-height:1.5;margin-bottom:20px">
        <template v-if="step === 'email'">Мы отправим 6-значный код на ваш email.</template>
        <template v-else>Код отправлен на <span style="color:#FFFFFF;font-family:'JetBrains Mono',monospace;font-size:12px">{{ auth.email }}</span></template>
      </div>

      <Transition name="slide" mode="out-in">
        <component
          :is="step === 'email' ? EmailStep : OtpStep"
          :key="step"
          v-bind="step === 'email'
            ? { loading: auth.loading, error: auth.error }
            : { email: auth.email, loading: auth.loading, error: auth.error, expiresAt: auth.codeExpiresAt }"
          @submit="step === 'email' ? handleEmailSubmit($event) : handleOtpSubmit($event)"
          @back="goBack"
          @resend="handleResend"
        />
      </Transition>
    </div>
    <ToastHost/>
  </div>
</template>

<script setup>
import { ref } from 'vue'
import { useRouter } from 'vue-router'
import { useAuthStore } from '../stores/auth'
import EmailStep from '../components/auth/EmailStep.vue'
import OtpStep from '../components/auth/OtpStep.vue'
import AppIcon from '../components/ui/AppIcon.vue'
import ToastHost from '../components/ui/ToastHost.vue'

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
