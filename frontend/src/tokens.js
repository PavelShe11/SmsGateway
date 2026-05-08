// JetBrains-inspired tokens

export const JB = {
  // surfaces
  bgPage:      '#0F172A',
  bgTool:      '#0B1120',
  bgEditor:    '#1B1F24',
  bgCard:      '#1E293B',
  bgGutter:    '#161A1F',
  bgStatusbar: '#0A0E14',
  bgRowHover:  '#2A2F36',
  bgRowSelect: '#214283',

  // borders
  borderSubtle: '#2B313A',
  borderStrong: '#3C4250',

  // text
  fg:         '#DCDCDC',
  fgMuted:    '#8A9199',
  fgDisabled: '#5C6370',

  // accents
  accent:   '#38BDF8',
  accentJB: '#87C3FF',

  // semantic
  semSuccess: '#6A8759',
  semWarning: '#CC7832',
  semError:   '#FF6B68',
  semInfo:    '#6897BB',
  semTrace:   '#9876AA',

  font:     "'Inter', system-ui, sans-serif",
  fontMono: "'JetBrains Mono', monospace",
}

// Backwards-compat default export (legacy code uses these names)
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
  accentDim:  '#0EA5E9',
  online:     JB.semSuccess,
  offline:    JB.fgDisabled,
  error:      JB.semError,
  pending:    JB.semWarning,
  font:       JB.font,
  fontMono:   JB.fontMono,
}

export const STATUS_META = {
  pending:        { label: 'Pending',        color: JB.semWarning, icon: 'clock' },
  canceled:       { label: 'Canceled',       color: JB.semTrace,   icon: 'ban' },
  processing:     { label: 'Processing',     color: JB.semInfo,    icon: 'loader' },
  sent:           { label: 'Sent',           color: JB.fgMuted,    icon: 'send' },
  delivered:      { label: 'Delivered',      color: JB.semSuccess, icon: 'checkCheck' },
  send_error:     { label: 'Send error',     color: JB.semError,   icon: 'alertTriangle' },
  delivery_error: { label: 'Delivery error', color: JB.semError,   icon: 'alertOctagon' },
}

export const STATUS_ORDER = ['pending','canceled','processing','sent','delivered','send_error','delivery_error']
