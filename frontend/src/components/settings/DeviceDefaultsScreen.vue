<template>
  <div style="flex:1;display:flex;flex-direction:column;background:var(--bg-page);color:var(--fg);min-height:0">
    <div style="flex:1;overflow:auto;padding:20px;display:flex;flex-direction:column;gap:16px">

      <div v-if="loading" style="font-size:13px;color:var(--fg-muted)">Загрузка...</div>

      <div v-else>
        <SectionHead italic="слепок">Настройки новых устройств</SectionHead>
        <div style="font-size:13px;color:var(--fg-muted);line-height:1.55;margin-bottom:14px">
          С какими значениями заводится устройство, впервые привязанное к этому аккаунту.
          Уже привязанные устройства не затрагиваются — их настройки правятся на карточке
          устройства и сохраняются даже после отвязки.
        </div>

        <div style="display:flex;flex-direction:column;gap:12px;max-width:420px">
          <label :style="rowStyle">
            <span :style="labelStyle">Отправка SMS включена</span>
            <input type="checkbox" v-model="form.is_active" :disabled="saving" @change="save"/>
          </label>

          <label :style="rowStyle">
            <span :style="labelStyle">Ёмкость очереди<br><span :style="hintStyle">1–200</span></span>
            <input type="number" min="1" max="200" v-model.number="form.queue_capacity"
                   :disabled="saving" @change="save" :style="inputStyle"/>
          </label>
        </div>
        <!-- Вес в балансировке правится на вкладке «Балансировка», рядом с весами уже
             привязанных устройств. form.balancer_weight здесь по-прежнему хранится и
             возится в PATCH нетронутым — эндпоинт принимает слепок только целиком. -->
      </div>

    </div>
  </div>
</template>

<script setup>
import { ref, reactive, onMounted } from 'vue'
import SectionHead from '../ui/SectionHead.vue'
import { getUserSettings, updateDeviceDefaults } from '../../api/user'
import { emitToast } from '../../composables/useToast'

const emit = defineEmits(['changed'])

const loading = ref(true)
const saving = ref(false)
const form = reactive({ is_active: true, queue_capacity: 30, balancer_weight: 1 })
// Снимок последнего сохранённого состояния: на отказе сервера форма откатывается к нему,
// иначе на экране осталось бы значение, которого в базе нет.
let saved = { ...form }

onMounted(async () => {
  try {
    const res = await getUserSettings()
    Object.assign(form, res.data.device_defaults)
    saved = { ...form }
  } catch {
    emitToast({ text: 'Не удалось загрузить настройки' })
  } finally {
    loading.value = false
  }
})

async function save() {
  if (saving.value) return
  saving.value = true
  try {
    await updateDeviceDefaults({ ...form })
    saved = { ...form }
    emit('changed', 'Настройки новых устройств: обновлены')
  } catch {
    Object.assign(form, saved)
    emitToast({ text: 'Не удалось сохранить настройки' })
  } finally {
    saving.value = false
  }
}

const rowStyle = {
  display: 'flex', alignItems: 'center', justifyContent: 'space-between',
  gap: '16px', padding: '14px 16px', borderRadius: '12px',
  background: 'var(--bg-card)', border: '1.5px solid var(--border-sub)', cursor: 'pointer',
}
const labelStyle = { fontSize: '13px', color: 'var(--fg)', lineHeight: 1.5 }
const hintStyle = { fontSize: '12px', color: 'var(--fg-muted)' }
const inputStyle = {
  width: '80px', padding: '6px 8px', borderRadius: '8px',
  background: 'var(--bg-editor)', border: '1.5px solid var(--border-sub)', color: 'var(--fg)',
  fontFamily: "'JetBrains Mono', monospace", fontSize: '13px', textAlign: 'right',
}
</script>
