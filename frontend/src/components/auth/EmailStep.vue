<template>
  <div style="display:flex;flex-direction:column;gap:12px">
    <BaseInput v-model="email" icon="mail" :placeholder="uiText.auth.emailPlaceholder" full mono :disabled="loading" @enter="submit"/>

    <p v-if="error" style="color:var(--sem-error);font-size:11px;font-family:'JetBrains Mono',monospace;display:flex;align-items:center;gap:5px;margin:0">
      <AppIcon name="alertTriangle" :size="11" color="currentColor"/> {{ error }}
    </p>

    <BaseButton variant="primary" size="lg" full hotkey="ctx.primary" :disabled="!email.includes('@') || loading" @click="submit">
      {{ loading ? uiText.common.sending : uiText.common.sendCode }}
    </BaseButton>
  </div>
</template>

<script setup>
import { uiText } from '../../resources/uiText.js'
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
