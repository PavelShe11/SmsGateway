<template>
  <svg :width="size" :height="size" viewBox="0 0 24 24" style="display:inline-block;flex-shrink:0;vertical-align:middle">
    <g v-if="paths[name]" v-html="paths[name]"
       fill="none" :stroke="color"
       :stroke-width="stroke"
       stroke-linecap="round" stroke-linejoin="round"/>
  </svg>
</template>

<script setup>
defineProps({
  name:   { type: String, required: true },
  size:   { type: Number, default: 16 },
  color:  { type: String, default: 'currentColor' },
  stroke: { type: Number, default: 1.5 },
})

const paths = {
  // nav
  grid:            '<rect x="3" y="3" width="7" height="9" rx="1"/><rect x="14" y="3" width="7" height="5" rx="1"/><rect x="14" y="12" width="7" height="9" rx="1"/><rect x="3" y="16" width="7" height="5" rx="1"/>',
  layoutDashboard: '<rect x="3" y="3" width="7" height="9" rx="1"/><rect x="14" y="3" width="7" height="5" rx="1"/><rect x="14" y="12" width="7" height="9" rx="1"/><rect x="3" y="16" width="7" height="5" rx="1"/>',
  sms:             '<path d="M21 15a2 2 0 01-2 2H7l-4 4V5a2 2 0 012-2h14a2 2 0 012 2z"/>',
  messageSquare:   '<path d="M21 15a2 2 0 01-2 2H7l-4 4V5a2 2 0 012-2h14a2 2 0 012 2z"/>',
  devices:         '<rect x="7" y="2" width="10" height="20" rx="2"/><path d="M11 18h2"/>',
  smartphone:      '<rect x="7" y="2" width="10" height="20" rx="2"/><path d="M11 18h2"/>',
  key:             '<circle cx="8" cy="15" r="4"/><path d="M10.85 12.15L19 4M18 5l3 3M15 8l3 3"/>',
  webhook:         '<circle cx="15" cy="4.5" r="2.25"/><path d="M15 6.75V15a5 5 0 01-10 0v-3"/><path d="M2.75 14.25L5 11.5l2.25 2.75"/>',

  // chrome
  search:          '<circle cx="11" cy="11" r="7"/><path d="M21 21l-4.3-4.3"/>',
  bell:            '<path d="M6 8a6 6 0 0112 0c0 7 3 9 3 9H3s3-2 3-9"/><path d="M10.3 21a1.94 1.94 0 003.4 0"/>',
  chevronRight:    '<path d="M9 18l6-6-6-6"/>',
  chevronDown:     '<path d="M6 9l6 6 6-6"/>',
  chevronUp:       '<path d="M18 15l-6-6-6 6"/>',
  chevronLeft:     '<path d="M15 18l-6-6 6-6"/>',
  chevronsUpDown:  '<path d="M7 15l5 5 5-5M7 9l5-5 5 5"/>',
  arrowRight:      '<path d="M5 12h14M13 5l7 7-7 7"/>',
  arrowLeft:       '<path d="M19 12H5M12 5l-7 7 7 7"/>',
  arrowDownLeft:   '<path d="M17 7L7 17M17 17H7V7"/>',
  arrowUpRight:    '<path d="M7 17L17 7M7 7h10v10"/>',
  x:               '<path d="M18 6L6 18M6 6l12 12"/>',
  check:           '<path d="M5 12l5 5L20 7"/>',
  copy:            '<rect x="9" y="9" width="13" height="13" rx="2"/><path d="M5 15H4a2 2 0 01-2-2V4a2 2 0 012-2h9a2 2 0 012 2v1"/>',
  plus:            '<path d="M12 5v14M5 12h14"/>',
  filter:          '<path d="M22 3H2l8 9.5V19l4 2v-8.5L22 3z"/>',
  refresh:         '<path d="M21 12a9 9 0 11-3-6.7M21 4v5h-5"/>',
  rotateCcw:       '<path d="M3 12a9 9 0 1 0 9-9 9.75 9.75 0 0 0-6.74 2.74L3 8"/><path d="M3 3v5h5"/>',
  download:        '<path d="M12 3v12m0 0l-4-4m4 4l4-4M4 17v3a1 1 0 001 1h14a1 1 0 001-1v-3"/>',
  moreHorizontal:  '<circle cx="12" cy="12" r="1"/><circle cx="19" cy="12" r="1"/><circle cx="5" cy="12" r="1"/>',
  moreVertical:    '<circle cx="12" cy="12" r="1"/><circle cx="12" cy="5" r="1"/><circle cx="12" cy="19" r="1"/>',
  edit:            '<path d="M11 4H4a2 2 0 00-2 2v14a2 2 0 002 2h14a2 2 0 002-2v-7M18.5 2.5a2.12 2.12 0 113 3L12 15l-4 1 1-4 9.5-9.5z"/>',
  trash:           '<path d="M3 6h18M8 6V4a2 2 0 012-2h4a2 2 0 012 2v2M19 6l-1 14a2 2 0 01-2 2H8a2 2 0 01-2-2L5 6"/>',
  unlink:          '<path d="M18.84 12.25l1.72-1.71a5 5 0 00-7.07-7.07l-1.72 1.71M5.17 11.75l-1.71 1.71a5 5 0 007.07 7.07l1.71-1.71M8 2v3M2 8h3M16 19v3M19 16h3"/>',
  externalLink:    '<path d="M14 4h6v6M20 4l-9 9M19 13v6a1 1 0 01-1 1H5a1 1 0 01-1-1V6a1 1 0 011-1h6"/>',

  // status
  clock:           '<circle cx="12" cy="12" r="9"/><path d="M12 7v5l3 2"/>',
  ban:             '<circle cx="12" cy="12" r="9"/><path d="M5.6 5.6l12.8 12.8"/>',
  loader:          '<path d="M12 3v3M12 18v3M5.6 5.6l2.1 2.1M16.3 16.3l2.1 2.1M3 12h3M18 12h3M5.6 18.4l2.1-2.1M16.3 7.7l2.1-2.1"/>',
  send:            '<path d="M22 2L11 13M22 2l-7 20-4-9-9-4 20-7z"/>',
  sendOut:         '<path d="M7 17L17 7M7 7h10v10"/>',
  sendIn:          '<path d="M17 7L7 17M17 17H7V7"/>',
  checkCheck:      '<path d="M2 12l5 5L17 7M12 12l5 5L22 7"/>',
  alertTriangle:   '<path d="M10.3 3.5L1.8 18a2 2 0 001.7 3h17a2 2 0 001.7-3L13.7 3.5a2 2 0 00-3.4 0z"/><path d="M12 9v4M12 17h.01"/>',
  alertOctagon:    '<path d="M7.9 2.5h8.2L21.5 7.9v8.2L16.1 21.5H7.9L2.5 16.1V7.9z"/><path d="M12 8v4M12 16h.01"/>',
  alert:           '<circle cx="12" cy="12" r="9"/><path d="M12 8v5M12 16.5v.01"/>',
  inbox:           '<path d="M22 12h-6l-2 3h-4l-2-3H2"/><path d="M5.5 5.5L2 12v6a2 2 0 002 2h16a2 2 0 002-2v-6l-3.5-6.5A2 2 0 0016.7 4H7.3a2 2 0 00-1.8 1.5z"/>',

  // device + misc
  bolt:            '<path d="M13 2L3 14h7l-1 8 11-14h-8l1-6z"/>',
  zap:             '<path d="M13 2L3 14h7l-1 8 11-14h-8l1-6z"/>',
  battery:         '<rect x="2" y="7" width="18" height="10" rx="2"/><path d="M22 11v2"/>',
  signal:          '<path d="M2 20h.01M7 20v-4M12 20v-8M17 20V8M22 20V4"/>',
  sim:             '<rect x="5" y="3" width="14" height="18" rx="2"/><path d="M5 11h14M12 11v10"/>',
  simCard:         '<rect x="5" y="2" width="14" height="20" rx="2"/><path d="M9 12h6M9 8h6M9 16h6M12 8v8"/>',
  layers:          '<path d="M12 2l10 6-10 6L2 8l10-6z"/><path d="M2 16l10 6 10-6"/><path d="M2 12l10 6 10-6"/>',
  user:            '<circle cx="12" cy="8" r="4"/><path d="M4 22a8 8 0 0116 0"/>',
  logout:          '<path d="M9 21H5a2 2 0 01-2-2V5a2 2 0 012-2h4M16 17l5-5-5-5M21 12H9"/>',
  logOut:          '<path d="M9 21H5a2 2 0 01-2-2V5a2 2 0 012-2h4M16 17l5-5-5-5M21 12H9"/>',
  mail:            '<rect x="2" y="4" width="20" height="16" rx="2"/><path d="M2 7l10 7L22 7"/>',
  eye:             '<path d="M2 12s3.5-7 10-7 10 7 10 7-3.5 7-10 7S2 12 2 12z"/><circle cx="12" cy="12" r="3"/>',
  eyeOff:          '<path d="M17.94 17.94A10.94 10.94 0 0112 19c-6.5 0-10-7-10-7a18.46 18.46 0 015.06-5.94M9.9 4.24A10.94 10.94 0 0112 4c6.5 0 10 7 10 7a18.5 18.5 0 01-2.16 3.19M14.12 14.12a3 3 0 11-4.24-4.24M1 1l22 22"/>',
  pause:           '<path d="M6 4h4v16H6zM14 4h4v16h-4z"/>',
  play:            '<path d="M5 3l16 9-16 9V3z"/>',
  phone:           '<path d="M22 16.92v3a2 2 0 01-2.18 2 19.79 19.79 0 01-8.63-3.07 19.5 19.5 0 01-6-6 19.79 19.79 0 01-3.07-8.67A2 2 0 014.11 2h3a2 2 0 012 1.72 12.84 12.84 0 00.7 2.81 2 2 0 01-.45 2.11L8.09 9.91a16 16 0 006 6l1.27-1.27a2 2 0 012.11-.45 12.84 12.84 0 002.81.7A2 2 0 0122 16.92z"/>',
  calendar:        '<rect x="3" y="4" width="18" height="17" rx="2"/><path d="M3 10h18M8 2v4M16 2v4"/>',
  deliveryFail:    '<circle cx="12" cy="12" r="9"/><path d="M9 9l6 6M15 9l-6 6"/>',
  sendFail:        '<path d="M5 13L4 14l9-7-7 7zm0 0l4 4 5-5"/>',
  settings:        '<circle cx="12" cy="12" r="3"/><path d="M19.4 15a1.65 1.65 0 00.33 1.82l.06.06a2 2 0 11-2.83 2.83l-.06-.06a1.65 1.65 0 00-1.82-.33 1.65 1.65 0 00-1 1.51V21a2 2 0 01-4 0v-.09A1.65 1.65 0 008.91 19.4a1.65 1.65 0 00-1.82.33l-.06.06a2 2 0 11-2.83-2.83l.06-.06a1.65 1.65 0 00.33-1.82 1.65 1.65 0 00-1.51-1H3a2 2 0 010-4h.09A1.65 1.65 0 004.6 8.91a1.65 1.65 0 00-.33-1.82l-.06-.06a2 2 0 112.83-2.83l.06.06a1.65 1.65 0 001.82.33H9a1.65 1.65 0 001-1.51V3a2 2 0 014 0v.09a1.65 1.65 0 001 1.51 1.65 1.65 0 001.82-.33l.06-.06a2 2 0 112.83 2.83l-.06.06a1.65 1.65 0 00-.33 1.82V9a1.65 1.65 0 001.51 1H21a2 2 0 010 4h-.09a1.65 1.65 0 00-1.51 1z"/>',
  shuffle:         '<path d="M16 3h5v5M4 20L21 3M21 16v5h-5M15 15l6 6M4 4l5 5"/>',
  activity:        '<path d="M22 12h-4l-3 9L9 3l-3 9H2"/>',
  info:            '<circle cx="12" cy="12" r="10"/><path d="M12 16v-4M12 8h.01"/>',
  menu:            '<path d="M3 6h18M3 12h18M3 18h18"/>',
}
</script>
