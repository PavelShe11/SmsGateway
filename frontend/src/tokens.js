// Aeza-inspired tokens (v3)

export const JB = {
  // surfaces
  bgPage:      '#191919',
  bgTool:      '#0C0C0C',
  bgEditor:    '#161616',
  bgCard:      '#202020',
  bgGutter:    '#141414',
  bgStatusbar: '#0A0A0A',
  bgRowHover:  '#242424',
  bgRowSelect: '#FF640020',

  // borders
  borderSubtle: '#242424',
  borderStrong: '#2E2E2E',

  // text
  fg:         '#FFFFFF',
  fgMuted:    '#666666',
  fgDisabled: '#3A3A3A',

  // accents
  accent:    '#FF6400',
  accentDim: '#CC5000',

  // semantic
  semSuccess: '#3ECF6A',
  semWarning: '#F59E0B',
  semError:   '#E84040',
  semInfo:    '#60A5FA',
  semTrace:   '#A78BFA',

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
  pending:        { label: 'Pending',        color: JB.semWarning, icon: 'clock' },
  canceled:       { label: 'Canceled',       color: JB.semTrace,   icon: 'ban' },
  processing:     { label: 'Processing',     color: JB.semInfo,    icon: 'loader' },
  sent:           { label: 'Sent',           color: JB.fgMuted,    icon: 'send' },
  delivered:      { label: 'Delivered',      color: JB.semSuccess, icon: 'checkCheck' },
  send_error:     { label: 'Send error',     color: JB.semError,   icon: 'alertTriangle' },
  delivery_error: { label: 'Delivery error', color: JB.semError,   icon: 'alertOctagon' },
}

export const STATUS_ORDER = ['pending','canceled','processing','sent','delivered','send_error','delivery_error']
