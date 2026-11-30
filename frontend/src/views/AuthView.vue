<template>
  <div class="auth-viewport" :style="{ '--auth-height': `${viewportHeight}px`, '--auth-top': `${viewportTop}px` }">
    <div class="auth-card" style="background:var(--bg-card);border:1px solid var(--border-str);border-radius:12px;padding:28px 28px 24px;width:100%;max-width:400px;box-sizing:border-box;box-shadow:0 20px 60px rgba(0,0,0,0.6)">

      <!-- Logo -->
      <div style="display:flex;align-items:center;gap:8px;margin-bottom:24px">
        <AppLogo :size="28"/>
        <span style="font-size:14px;font-weight:800;color:var(--fg)">{{ uiText.common.appName }}</span>
      </div>

      <!-- Subtitle two-line aeza style -->
      <div style="font-size:11px;font-style:italic;color:var(--fg-muted);margin-bottom:4px">{{ uiText.auth.controlPanel }}</div>
      <div style="font-size:22px;font-weight:900;color:var(--fg);letter-spacing:-0.02em;margin-bottom:6px">
        {{ step === 'email' ? uiText.auth.signInTitle : uiText.auth.enterCode }}
      </div>
      <div style="font-size:13px;color:var(--fg-muted);line-height:1.5;margin-bottom:20px">
        <template v-if="step === 'email'">{{ uiText.auth.deliveryHelp }}</template>
        <template v-else>{{ uiText.auth.sentTo }} <span style="color:var(--fg);font-family:'JetBrains Mono',monospace;font-size:12px">{{ auth.email }}</span></template>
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
import { uiText } from '../resources/uiText.js'
import { ref, onMounted, onUnmounted } from 'vue'
import { useRouter } from 'vue-router'
import { useAuthStore } from '../stores/auth'
import EmailStep from '../components/auth/EmailStep.vue'
import OtpStep from '../components/auth/OtpStep.vue'
import AppLogo from '../components/ui/AppLogo.vue'
import ToastHost from '../components/ui/ToastHost.vue'

const router = useRouter()
const auth = useAuthStore()

const step = ref('email')
const viewport = window.visualViewport
const viewportHeight = ref(viewport?.height ?? window.innerHeight)
const viewportTop = ref(viewport?.offsetTop ?? 0)
function updateViewport() {
  viewportHeight.value = viewport?.height ?? window.innerHeight
  viewportTop.value = viewport?.offsetTop ?? 0
}

onMounted(() => {
  viewport?.addEventListener('resize', updateViewport)
  viewport?.addEventListener('scroll', updateViewport)
  window.addEventListener('resize', updateViewport)
  updateViewport()
})

onUnmounted(() => {
  viewport?.removeEventListener('resize', updateViewport)
  viewport?.removeEventListener('scroll', updateViewport)
  window.removeEventListener('resize', updateViewport)
})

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
.auth-viewport {
  position: fixed;
  top: calc(var(--auth-top) / var(--app-scale));
  left: 0;
  width: 100%;
  height: calc(var(--auth-height) / var(--app-scale));
  overflow-y: auto;
  padding: 12px;
  display: flex;
  flex-direction: column;
  background: var(--bg-page);
  color: var(--fg);
  transition: height 240ms ease-out;
}
.auth-card {
  flex-shrink: 0;
  margin: auto;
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

@media (prefers-reduced-motion: reduce) {
  .auth-viewport,
  .slide-enter-active,
  .slide-leave-active {
    transition: none;
  }
}
</style>
