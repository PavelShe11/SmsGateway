<template>
  <div>
    <div style="font-size:18px;font-weight:600;color:#DCDCDC;letter-spacing:-0.01em">Sign in to continue</div>
    <div style="font-size:12px;color:#8A9199;margin-top:6px;line-height:1.5">
      We will send a 6-digit code to your email. If no account exists, it will be created automatically.
    </div>

    <div style="margin-top:20px;display:flex;flex-direction:column;gap:10px">
      <label style="font-size:11px;font-weight:600;color:#8A9199;text-transform:uppercase;letter-spacing:0.06em">Email</label>
      <BaseInput v-model="email" icon="mail" placeholder="you@example.com" full mono :disabled="loading" @enter="submit"/>

      <p v-if="error" style="color:#FF6B68;font-size:11px;font-family:'JetBrains Mono',monospace;display:flex;align-items:center;gap:5px;margin:0">
        <AppIcon name="alertTriangle" :size="11" color="currentColor"/> {{ error }}
      </p>

      <BaseButton variant="primary" size="lg" full :disabled="!email.includes('@') || loading" :style="{ marginTop: '4px' }" @click="submit">
        {{ loading ? 'Sending...' : 'Send code' }}
      </BaseButton>
    </div>
  </div>
</template>

<script setup>
import { ref } from 'vue'
import BaseInput from '../ui/BaseInput.vue'
import BaseButton from '../ui/BaseButton.vue'
import AppIcon from '../ui/AppIcon.vue'

defineProps({
  loading: Boolean,
  error: String,
})

const emit = defineEmits(['submit'])

const email = ref('')

function submit() {
  if (!email.value || !email.value.includes('@')) return
  emit('submit', email.value)
}
</script>
