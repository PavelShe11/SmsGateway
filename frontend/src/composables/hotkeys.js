import { shallowReactive, onMounted, onBeforeUnmount, watch, toValue, unref } from 'vue'

export const IS_MAC = /Mac|iPhone|iPad/.test(navigator.userAgent)
const SEQ_TIMEOUT = 1200
const HOLD_MS = 450

// keys: аккорд по физической клавише (e.code) — работает в русской раскладке.
// then: вторая клавиша последовательности (⌘G, затем буква).
// scope/group: раздел палитры; команды без них — только подсказки и обработчики.
export const COMMANDS = [
  { id: 'palette',         label: 'Команды и поиск', keys: ['Mod', 'K'] },
  { id: 'hints',           label: 'Метки на всех элементах экрана', keys: ['Mod', '.'], group: 'tool', icon: 'zap', kw: 'клик нажать кнопка выбрать элемент' },
  { id: 'nav.dashboard',   label: 'Дашборд',    keys: ['Mod', 'G'], then: 'D', group: 'nav', icon: 'layoutDashboard', kw: 'dashboard обзор главная' },
  { id: 'nav.sms',         label: 'Сообщения',  keys: ['Mod', 'G'], then: 'S', group: 'nav', icon: 'messageSquare', kw: 'sms смс' },
  { id: 'nav.devices',     label: 'Устройства', keys: ['Mod', 'G'], then: 'U', group: 'nav', icon: 'smartphone', kw: 'devices телефоны' },
  { id: 'nav.apikeys',     label: 'API ключи',  keys: ['Mod', 'G'], then: 'K', group: 'nav', icon: 'key', kw: 'api keys токен' },
  { id: 'nav.webhooks',    label: 'Вебхуки',    keys: ['Mod', 'G'], then: 'V', group: 'nav', icon: 'webhook', kw: 'webhooks hooks' },
  { id: 'settings',        label: 'Настройки',  keys: ['Mod', 'G'], then: 'O', group: 'nav', icon: 'settings', kw: 'settings опции балансировка' },
  { id: 'nav.account',     label: 'Меню аккаунта', keys: ['Mod', 'G'], then: 'A', group: 'nav', icon: 'user', kw: 'account профиль' },
  { id: 'nav.logout',      label: 'Выйти',      keys: ['Mod', 'G'], then: 'X', group: 'nav', icon: 'logOut', kw: 'logout выход' },
  { id: 'sms.send',        label: 'Отправить SMS', keys: ['Mod', 'Enter'], scope: 'sms', icon: 'send', kw: 'send' },
  { id: 'sms.phone',       label: 'Новое сообщение', scope: 'sms', icon: 'edit', kw: 'написать номер compose' },
  { id: 'sms.search',      label: 'Поиск по сообщениям', scope: 'sms', icon: 'search', kw: 'найти фильтр' },
  { id: 'sms.refresh',     label: 'Обновить список', keys: ['Mod', 'R'], scope: 'sms', icon: 'refresh' },
  { id: 'devices.connect', label: 'Подключить устройство', keys: ['Mod', 'B'], scope: 'devices', icon: 'plus', kw: 'добавить qr' },
  { id: 'devices.refresh', label: 'Обновить список', keys: ['Mod', 'R'], scope: 'devices', icon: 'refresh' },
  { id: 'apikeys.refresh', label: 'Обновить список', keys: ['Mod', 'R'], scope: 'apikeys', icon: 'refresh' },
  { id: 'webhooks.refresh', label: 'Обновить список', keys: ['Mod', 'R'], scope: 'webhooks', icon: 'refresh' },
  { id: 'device.refresh', label: 'Обновить данные', keys: ['Mod', 'R'], scope: 'device', icon: 'refresh' },
  { id: 'apikeys.create',  label: 'Создать API-ключ', keys: ['Mod', 'B'], scope: 'apikeys', icon: 'plus', kw: 'новый ключ' },
  { id: 'webhooks.create', label: 'Создать вебхук', keys: ['Mod', 'B'], scope: 'webhooks', icon: 'plus', kw: 'новый webhook' },
  { id: 'sms.find',        hidden: true },
  // контекстные: один аккорд, смысл определяет верхний слой (модалка › drawer › экран)
  { id: 'ctx.primary',  keys: ['Mod', 'Enter'] },
  { id: 'ctx.retry',    keys: ['Mod', 'R'] },
  { id: 'ctx.reconnect', keys: ['Mod', 'U'] },
  { id: 'ctx.copy',     keys: ['Mod', 'D'] },
  { id: 'ctx.save',     keys: ['Mod', 'S'] },
  { id: 'ctx.open',     keys: ['Mod', 'O'] },
  { id: 'ctx.pause',    keys: ['Mod', 'P'] },
  { id: 'ctx.resume',   keys: ['Mod', 'E'] },
  { id: 'ctx.back',     keys: ['Mod', '['] },
  { id: 'ctx.delete',   keys: ['Mod', 'Backspace'], noType: true },
  { id: 'ctx.all',      keys: ['Mod', 'A'], noType: true },
  { id: 'page.prev',    keys: ['Mod', '←'], noType: true },
  { id: 'page.next',    keys: ['Mod', '→'], noType: true },
  { id: 'tab.prev',     keys: ['Mod', ';'] },
  { id: 'tab.next',     keys: ['Mod', "'"] },
  { id: 'opt.prev',     keys: ['Mod', '↑'], noType: true },
  { id: 'opt.next',     keys: ['Mod', '↓'], noType: true },
  { id: 'esc',          label: 'Закрыть', keys: ['Esc'] },
]
export const HK = Object.fromEntries(COMMANDS.map(h => [h.id, h]))

const CODE_MAP = { '/': 'Slash', '.': 'Period', ',': 'Comma', ';': 'Semicolon', "'": 'Quote', '[': 'BracketLeft', '←': 'ArrowLeft', '→': 'ArrowRight', '↑': 'ArrowUp', '↓': 'ArrowDown', Backspace: 'Backspace' }
const CODES = k => k === 'Enter' ? ['Enter', 'NumpadEnter'] : CODE_MAP[k] ? [CODE_MAP[k]] : /^\d$/.test(k) ? ['Digit' + k, 'Numpad' + k] : ['Key' + k]
const keyLabel = k => k === 'Backspace' ? '⌫' : k === '↑' || k === '↓' ? k : k === 'Mod' ? (IS_MAC ? '⌘' : 'Ctrl') : k === 'Enter' ? (IS_MAC ? '↵' : 'Enter') : k
export const chordText = keys => keys[0] === '↑' ? keys.join('') : keys.map(keyLabel).join(IS_MAC ? '' : '+')
export const hotkeyText = id => { const h = HK[id]; if (!h?.keys) return ''; return chordText(h.keys) + (h.then ? ' ' + h.then : '') }
export const hotkeyTitle = (label, id) => hotkeyText(id) ? `${label} (${hotkeyText(id)})` : label

// ── состояние ──
// shallowReactive: в hints лежат DOM-элементы, глубокий proxy им не нужен
export const hkState = shallowReactive({ pending: false, reveal: false, palette: false, hints: null, typed: '' })
const handlers = {}
const layers = []

function hkSet(p) {
  Object.assign(hkState, p)
  document.body.classList.toggle('az-gpending', hkState.pending)
  document.body.classList.toggle('az-reveal', hkState.reveal)
}
export const openPalette = () => hkSet({ palette: true })
export const closePalette = () => hkSet({ palette: false })

const topLayer = () => { const l = document.querySelectorAll('[data-hk-layer]'); return l[l.length - 1] || null }

function activeEntry(id) {
  const list = handlers[id]
  if (!list) return null
  const top = topLayer()
  const modal = !!document.querySelector('[data-hk-layer="modal"]')
  for (let i = list.length - 1; i >= 0; i--) {
    const e = list[i]
    if (!e.enabled()) continue
    if (e.el) {
      const el = e.el()
      if (!el || !el.isConnected || !el.getClientRects().length) continue
      if (top && !top.contains(el)) continue
    } else if (modal && HK[id]?.scope !== 'modal') continue
    return e
  }
  return null
}
export const hkActive = id => !!activeEntry(id)
export function hkRun(id, arg) { const a = activeEntry(id); if (a) a.fn(arg); return !!a }

// id и enabled — значение, ref или геттер; el — template-ref элемента или компонента.
// Обработчик без el глушится, пока открыта модалка.
export function useHotkey(id, handler, { enabled = true, el = null } = {}) {
  let entry = null
  let key = null
  onMounted(() => {
    key = toValue(id)
    if (!key) return
    entry = {
      fn: (...a) => handler(...a),
      enabled: () => !!toValue(enabled),
      el: el ? () => { const v = unref(el); return v?.$el ?? v } : null,
    }
    ;(handlers[key] = handlers[key] || []).push(entry)
  })
  onBeforeUnmount(() => {
    if (!entry) return
    const l = handlers[key]
    l.splice(l.indexOf(entry), 1)
  })
}

// Esc закрывает верхний открытый слой
export function useEscLayer(open, close, { modal = false } = {}) {
  let layer = null
  const drop = () => { const i = layers.indexOf(layer); if (i >= 0) layers.splice(i, 1); layer = null }
  watch(() => toValue(open), v => {
    drop()
    if (v) { layer = { close: () => close(), modal }; layers.push(layer) }
  }, { immediate: true })
  onBeforeUnmount(drop)
}

// ── глобальный слушатель ──
const MOD_KEY = IS_MAC ? 'Meta' : 'Control'
let seqTimer = null
let holdTimer = null
const endSeq = () => { clearTimeout(seqTimer); hkSet({ pending: false }) }
const runId = (id, e) => { const a = activeEntry(id); if (!a) return false; e.preventDefault(); a.fn(); return true }

function onKeyDown(e) {
  if (e.isComposing || e.keyCode === 229) return
  if (e.key === MOD_KEY) { if (!e.repeat) { clearTimeout(holdTimer); holdTimer = setTimeout(() => hkSet({ reveal: true }), HOLD_MS) } return }
  clearTimeout(holdTimer)
  const t = e.target
  const typing = t && (t.tagName === 'INPUT' || t.tagName === 'TEXTAREA' || t.tagName === 'SELECT' || t.isContentEditable)
  if (hkState.palette && e.key !== 'Escape' && !(e.code === 'KeyK' && (IS_MAC ? e.metaKey : e.ctrlKey))) return
  if (e.key === 'Escape') {
    endSeq()
    const top = layers[layers.length - 1]
    if (top) { e.preventDefault(); top.close() }
    return
  }
  if (hkState.pending) {
    if (['Shift', 'Alt', MOD_KEY].includes(e.key)) return
    if (e.code === 'KeyG') { e.preventDefault(); clearTimeout(seqTimer); return }
    endSeq()
    const h = COMMANDS.find(c => c.then && CODES(c.then).includes(e.code))
    if (h) runId(h.id, e)
    return
  }
  const mod = IS_MAC ? e.metaKey : e.ctrlKey
  if (!mod || e.altKey || e.shiftKey || (IS_MAC ? e.ctrlKey : e.metaKey)) return
  if (hkState.palette && e.code === 'KeyK') { e.preventDefault(); hkSet({ palette: false }); return }
  const hits = COMMANDS.filter(h => h.keys?.[0] === 'Mod' && CODES(h.keys[1]).includes(e.code) && !(h.noType && typing))
  if (!hits.length) return
  if (hits.some(h => h.then)) {
    if (!hits.some(h => hkActive(h.id))) return
    e.preventDefault(); clearTimeout(seqTimer); hkSet({ pending: true }); return
  }
  hits.some(h => runId(h.id, e))
}

function onKeyUp(e) {
  if (e.code === 'KeyG' && hkState.pending) { clearTimeout(seqTimer); seqTimer = setTimeout(endSeq, SEQ_TIMEOUT) }
  if (e.key === MOD_KEY) { clearTimeout(holdTimer); hkSet({ reveal: false }) }
}

function onBlur() { clearTimeout(holdTimer); hkSet({ reveal: false }); endSeq() }

// ── режим меток (⌘.) ──
const NATIVE = 'button,a[href],input:not([type=hidden]),textarea,select,[role=button],[role=tab],[role=option],[contenteditable=true]'
const EDITABLE = 'input:not([type=checkbox]):not([type=radio]),textarea,select,[contenteditable=true]'

export function collectTargets() {
  const vw = innerWidth
  const vh = innerHeight
  const out = []
  for (const el of document.body.querySelectorAll('*')) {
    if (el.closest('[data-hk-skip]')) continue
    if (!el.matches(NATIVE)) {
      if (getComputedStyle(el).cursor !== 'pointer') continue
      const p = el.parentElement
      if (p && getComputedStyle(p).cursor === 'pointer' && !p.matches(NATIVE)) continue
      if (p && p.closest(NATIVE)) continue
    }
    if (el.disabled || el.getAttribute('aria-disabled') === 'true') continue
    const r = el.getBoundingClientRect()
    if (r.width < 6 || r.height < 6 || r.bottom <= 0 || r.right <= 0 || r.top >= vh || r.left >= vw) continue
    const cx = Math.min(Math.max(r.left + r.width / 2, 1), vw - 2)
    const cy = Math.min(Math.max(r.top + r.height / 2, 1), vh - 2)
    const hit = document.elementFromPoint(cx, cy)
    if (!hit || !(el === hit || el.contains(hit) || hit.contains(el))) continue
    out.push({ el, r })
  }
  return out
}

const ownText = el => { let t = el.innerText || ''; el.querySelectorAll('.az-kh').forEach(k => { if (k.innerText) t = t.replace(k.innerText, '') }); return t }
export const targetLabel = el => (el.getAttribute('aria-label') || el.getAttribute('title') || el.placeholder || ownText(el) || el.value || '')
  .replace(/\s*\((⌘|Ctrl)[^)]*\)\s*$/, '').replace(/\s+/g, ' ').trim().slice(0, 60)
export const isEditable = el => el.matches(EDITABLE)

export function activate(el) {
  if (!el.isConnected) return
  if (el.matches(EDITABLE)) {
    el.focus()
    if (el.tagName === 'SELECT') try { el.showPicker() } catch { /* браузер не поддерживает */ }
    return
  }
  ;['mousedown', 'mouseup'].forEach(t => el.dispatchEvent(new MouseEvent(t, { bubbles: true, cancelable: true, view: window })))
  el.click()
}

const HINT_CH = 'ASDFGHJKLQWERTYUIOPZXCVBNM'
export function startHints() {
  const t = collectTargets()
  if (!t.length) return
  const one = t.length <= HINT_CH.length
  const ch = HINT_CH.length
  const hints = t.map((o, i) => ({ ...o, code: one ? HINT_CH[i] : HINT_CH[(i / ch | 0) % ch] + HINT_CH[i % ch] }))
  endSeq()
  hkSet({ hints, typed: '', palette: false })
}
const endHints = () => hkSet({ hints: null, typed: '' })

function onHintKey(e) {
  if (!hkState.hints) return
  e.preventDefault(); e.stopImmediatePropagation()
  if (e.isComposing) return
  const mod = IS_MAC ? e.metaKey : e.ctrlKey
  if (e.key === 'Escape' || (mod && e.code === 'Period')) return endHints()
  if (e.key === 'Backspace') return hkSet({ typed: hkState.typed.slice(0, -1) })
  const m = /^Key([A-Z])$/.exec(e.code)
  if (!m || mod) return
  const typed = hkState.typed + m[1]
  const left = hkState.hints.filter(h => h.code.startsWith(typed))
  if (!left.length) return
  if (left.length === 1 && left[0].code === typed) { const el = left[0].el; endHints(); setTimeout(() => activate(el), 0); return }
  hkSet({ typed })
}

let installed = false
export function installHotkeys() {
  if (installed) return
  installed = true
  document.addEventListener('keydown', onKeyDown)
  document.addEventListener('keyup', onKeyUp)
  window.addEventListener('blur', onBlur)
  window.addEventListener('keydown', onHintKey, true)
  addEventListener('scroll', () => { if (hkState.hints) endHints() }, true)
  addEventListener('resize', () => { if (hkState.hints) endHints() })
  addEventListener('mousedown', () => { if (hkState.hints) endHints() }, true)
}
