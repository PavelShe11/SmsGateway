import { ref } from 'vue'

const toasts = ref([])

let counter = 0

export function emitToast({ text, kind = 'ok', duration = 4000 }) {
  const id = ++counter
  toasts.value.push({ id, text, kind })
  setTimeout(() => {
    toasts.value = toasts.value.filter(t => t.id !== id)
  }, duration)
}

export function useToast() {
  return { toasts, emit: emitToast }
}
