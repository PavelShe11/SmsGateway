import { ref } from 'vue'

const toasts = ref([])

let counter = 0

export function dismissToast(id) {
  toasts.value = toasts.value.filter(t => t.id !== id)
}

export function emitToast({ text, kind = 'ok', duration = 4000 }) {
  const id = ++counter
  toasts.value.push({ id, text, kind })
  setTimeout(() => dismissToast(id), duration)
}

export function useToast() {
  return { toasts, emit: emitToast, dismiss: dismissToast }
}
