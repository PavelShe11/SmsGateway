import { uiText } from './resources/uiText.js'
// Aeza-inspired tokens (v3)

export const JB = {
  // surfaces
  bgBase:      '#181B1F',
  bgPage:      '#0F1014',
  bgTool:      '#181B1F',
  bgEditor:    '#111317',
  bgCard:      '#181B1F',
  bgGutter:    '#20232A',
  bgStatusbar: '#181B1F',
  bgRowHover:  '#23262D',
  bgRowSelect: '#FF640020',
  bgInput:     '#111317',

  // borders
  borderSubtle: '#2C3038',
  borderStrong: '#3D424C',

  // text
  fg:         '#E6E7EB',
  fgMuted:    '#A0A4AF',
  fgDisabled: '#5E636E',

  // accents
  accent:    '#FF6400',
  accentDim: '#CC5000',

  // semantic
  semSuccess: '#3ECF6A',
  semWarning: '#F5B83B',
  semError:   '#F2495C',
  semInfo:    '#5794F2',
  semTrace:   '#B877D9',

  font:     "'Manrope', system-ui, sans-serif",
  fontMono: "'JetBrains Mono', monospace",
}

// Backwards-compat default export
export default {
  page:       JB.bgPage,
  side:       JB.bgTool,
  card:       JB.bgCard,
  cardHi:     JB.borderStrong,
  rowHover:   JB.bgRowHover,
  text:       JB.fg,
  text2:      JB.fgMuted,
  text3:      JB.fgDisabled,
  border:     JB.borderStrong,
  borderSoft: JB.borderSubtle,
  accent:     JB.accent,
  accentDim:  JB.accentDim,
  online:     JB.semSuccess,
  offline:    JB.fgDisabled,
  error:      JB.semError,
  pending:    JB.semWarning,
  font:       JB.font,
  fontMono:   JB.fontMono,
}

export const STATUS_META = {
  pending:        { label: uiText.common.pending,        color: JB.semWarning, icon: 'clock' },
  received:       { label: uiText.common.received,       color: JB.semInfo,    icon: 'arrowDownLeft' },
  canceled:       { label: uiText.common.canceled,       color: JB.semTrace,   icon: 'ban' },
  on_device:     { label: uiText.common.onDevice,     color: JB.semInfo,    icon: 'loader' },
  sent:           { label: uiText.common.sent,           color: JB.fgMuted,    icon: 'send' },
  delivered:      { label: uiText.common.delivered,      color: JB.semSuccess, icon: 'checkCheck' },
  send_error:     { label: uiText.common.sendError,     color: JB.semError,   icon: 'alertTriangle' },
  delivery_error: { label: uiText.common.deliveryError, color: JB.semError,   icon: 'alertOctagon' },
}

export const STATUS_ORDER = ['pending','canceled','on_device','sent','delivered','send_error','delivery_error']
