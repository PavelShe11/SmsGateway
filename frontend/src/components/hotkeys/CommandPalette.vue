<template>
  <div style="position:fixed;inset:0;z-index:250;background:rgba(0,0,0,0.6);display:flex;justify-content:center;align-items:flex-start;padding-top:14vh;animation:az-fade 100ms ease"
    @mousedown="$emit('close')">
    <div role="dialog" aria-label="Команды и поиск" data-hk-skip
      style="width:560px;max-width:calc(100vw - 32px);background:var(--bg-card);border:1px solid var(--border-str);border-radius:12px;box-shadow:0 24px 64px rgba(0,0,0,0.6);overflow:hidden;animation:az-pop 140ms ease"
      @mousedown.stop>
      <div style="display:flex;align-items:center;gap:10px;height:48px;padding:0 16px;border-bottom:1px solid var(--border-sub)">
        <AppIcon name="search" :size="16" color="var(--fg-muted)"/>
        <input ref="inputEl" v-model="q" placeholder="Команда, раздел или номер телефона" spellcheck="false"
          style="flex:1;min-width:0;height:100%;border:none;outline:none;background:transparent;color:var(--fg);font-family:inherit;font-size:14px;font-weight:500"
          @input="act = 0" @keydown="onKey"/>
        <KeyHint id="esc"/>
      </div>
      <div ref="listEl" style="max-height:360px;overflow-y:auto;padding:6px;position:relative">
        <div v-for="g in shown" :key="g.title">
          <div style="font-size:11px;font-weight:700;color:var(--fg-muted);text-transform:uppercase;letter-spacing:0.06em;padding:10px 10px 4px">{{ g.title }}</div>
          <div v-for="c in g.items" :key="c.id" :data-act="indexOf(c) === active ? '1' : undefined"
            :style="rowStyle(indexOf(c) === active)"
            @mousemove="act = indexOf(c)" @click="run(c)">
            <AppIcon :name="c.icon" :size="14" :color="indexOf(c) === active ? 'var(--accent)' : 'var(--fg-muted)'"/>
            <span style="flex:1;min-width:0;overflow:hidden;text-overflow:ellipsis;white-space:nowrap">{{ c.label }}</span>
            <KeyHint v-if="c.keys || c.hk" :id="c.hk || c.id"/>
          </div>
        </div>
        <div v-if="!flat.length" style="padding:16px 10px;font-size:13px;color:var(--fg-muted)">Ничего не найдено</div>
      </div>
      <div style="display:flex;gap:16px;padding:9px 16px;border-top:1px solid var(--border-sub);font-size:11.5px;color:var(--fg-muted);flex-wrap:wrap">
        <span><KeyHint :keys="['↑', '↓']" style="margin-right:6px"/>выбор</span>
        <span><KeyHint :keys="['Enter']" style="margin-right:6px"/>выполнить</span>
        <span style="margin-left:auto"><KeyHint id="hints" style="margin-right:6px"/>метки на экране</span>
      </div>
    </div>
  </div>
</template>

<script setup>
import { ref, computed, onMounted, nextTick, watch } from 'vue'
import AppIcon from '../ui/AppIcon.vue'
import KeyHint from './KeyHint.vue'
import { COMMANDS, hkActive, hkRun, collectTargets, targetLabel, isEditable, activate, useEscLayer } from '../../composables/hotkeys'

const emit = defineEmits(['close'])
useEscLayer(true, () => emit('close'), { modal: true })

const q = ref('')
const act = ref(0)
const inputEl = ref(null)
const listEl = ref(null)

// Элементы экрана собираются один раз при открытии: палитра ещё не в DOM, под ней DOM не меняется.
const seen = new Set(COMMANDS.map(c => c.label))
const els = collectTargets()
  .map(({ el }) => ({ el, label: targetLabel(el) }))
  .filter(o => o.label && o.label.length > 1 && !seen.has(o.label) && seen.add(o.label))
  .map((o, i) => ({ id: 'el' + i, el: o.el, label: o.label, icon: isEditable(o.el) ? 'edit' : 'arrowRight', hk: o.el.getAttribute('data-hk') || undefined }))

const normQ = s => s.toLowerCase().replace(/ё/g, 'е')
const query = computed(() => q.value.trim())
const match = c => !query.value || normQ(c.label + ' ' + (c.kw || '')).includes(normQ(query.value))

const shown = computed(() => {
  const avail = COMMANDS.filter(c => c.label && !c.hidden && (c.scope || c.group) && hkActive(c.id) && match(c))
  const groups = [
    { title: 'На этом экране', items: avail.filter(c => c.scope) },
    { title: 'Перейти', items: avail.filter(c => c.group === 'nav') },
    { title: 'Элементы экрана', items: els.filter(match) },
    { title: 'Клавиатура', items: avail.filter(c => c.group === 'tool') },
  ]
  if (query.value && hkActive('sms.find')) {
    const g = { title: 'Поиск', items: [{ id: 'sms.find', label: `Искать «${query.value}» в сообщениях`, icon: 'search', arg: query.value }] }
    if (/^[+\d][\d\s()+-]{2,}$/.test(query.value) || !avail.length) groups.unshift(g)
    else groups.push(g)
  }
  return groups.filter(g => g.items.length)
})
const flat = computed(() => shown.value.flatMap(g => g.items))
const active = computed(() => Math.min(act.value, flat.value.length - 1))
const indexOf = c => flat.value.indexOf(c)

const rowStyle = on => ({
  height: '36px', padding: '0 10px', borderRadius: '6px', display: 'flex', alignItems: 'center', gap: '10px',
  cursor: 'pointer', background: on ? 'var(--row-hover)' : 'transparent', color: on ? 'var(--fg)' : '#C9CBD1',
  fontSize: '13px', fontWeight: on ? 600 : 500,
})

function run(c) {
  if (!c) return
  emit('close')
  setTimeout(() => (c.el ? activate(c.el) : hkRun(c.id, c.arg)), 0)
}

function onKey(e) {
  const n = flat.value.length
  if (!n) return
  if (e.key === 'ArrowDown') { e.preventDefault(); act.value = (active.value + 1) % n }
  else if (e.key === 'ArrowUp') { e.preventDefault(); act.value = (active.value - 1 + n) % n }
  else if (e.key === 'Enter' && !e.metaKey && !e.ctrlKey) { e.preventDefault(); run(flat.value[active.value]) }
}

onMounted(() => inputEl.value?.focus())

// активная строка всегда в видимой части списка
watch(active, async () => {
  await nextTick()
  const p = listEl.value
  const el = p?.querySelector('[data-act="1"]')
  if (!el) return
  if (el.offsetTop < p.scrollTop) p.scrollTop = el.offsetTop - 30
  else if (el.offsetTop + el.offsetHeight > p.scrollTop + p.clientHeight) p.scrollTop = el.offsetTop + el.offsetHeight - p.clientHeight + 6
})
</script>
