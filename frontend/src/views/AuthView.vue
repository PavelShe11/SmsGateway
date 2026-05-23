<template>
  <div style="width:100%;height:100%;background:#0F172A;color:#DCDCDC;display:flex;align-items:center;justify-content:center;font-family:'Inter',system-ui,sans-serif">
    <div style="background:#1E293B;border:1px solid #2B313A;border-radius:6px;padding:32px 32px 28px;width:100%;max-width:360px;box-sizing:border-box">

      <!-- Logo -->
      <div style="display:flex;align-items:center;gap:8px;margin-bottom:28px">
        <div style="width:24px;height:24px;border-radius:4px;background:#38BDF8;display:flex;align-items:center;justify-content:center">
          <AppIcon name="messageSquare" :size="14" color="#0B1120" :stroke="1.8"/>
        </div>
        <span style="font-size:13px;font-weight:700;color:#DCDCDC">SMS Gateway</span>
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
