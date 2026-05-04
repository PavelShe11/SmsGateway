<template>
  <div class="step">
    <p class="subtitle">Введите email — мы отправим код подтверждения</p>

    <form @submit.prevent="submit">
      <div class="field">
        <input
          v-model="email"
          type="email"
          placeholder="E-mail"
          autocomplete="email"
          autofocus
          required
          :disabled="loading"
          class="input"
          :class="{ 'input--error': error }"
        />
      </div>

      <p v-if="error" class="error-text">{{ error }}</p>

      <button type="submit" :disabled="!email || loading" class="btn-primary">
        <span v-if="loading">Отправка...</span>
        <span v-else>Получить код</span>
      </button>
    </form>
  </div>
</template>

<script setup>
import { ref } from 'vue'

const props = defineProps({
  loading: Boolean,
  error: String,
})

const emit = defineEmits(['submit'])

const email = ref('')

function submit() {
  if (!email.value) return
  emit('submit', email.value)
}
</script>

<style scoped>
.subtitle {
  font-size: 14px;
  color: var(--text-muted);
  text-align: center;
  margin-bottom: 24px;
}

.field {
  margin-bottom: 16px;
}

.input {
  width: 100%;
  padding: 12px 16px;
  border: 1.5px solid var(--input-border);
  border-radius: 10px;
  background: var(--input-bg);
  font-size: 15px;
  color: var(--text-main);
  outline: none;
  transition: border-color 0.2s;
}

.input:focus {
  border-color: var(--input-border-focus);
}

.input--error {
  border-color: var(--error);
}

.input:disabled {
  opacity: 0.6;
}

.error-text {
  color: var(--error);
  font-size: 13px;
  margin-bottom: 12px;
}

.btn-primary {
  width: 100%;
  padding: 13px;
  background: var(--primary);
  color: white;
  border: none;
  border-radius: 10px;
  font-size: 15px;
  font-weight: 600;
  transition: background 0.2s;
}

.btn-primary:hover:not(:disabled) {
  background: var(--primary-hover);
}

.btn-primary:disabled {
  background: var(--primary-disabled);
  cursor: not-allowed;
}
</style>
