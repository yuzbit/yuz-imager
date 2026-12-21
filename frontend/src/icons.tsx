import mark from './assets/mark.svg'
// Thin line icons, drawn in currentColor.
const line = { fill: 'none', stroke: 'currentColor', strokeLinecap: 'round', strokeLinejoin: 'round' } as const

// a pomelo with a USB plug cut out of it, Yuz Imager's mark (yuz: pomelo)
export const logo = <img src={mark} width="18" height="18" alt="" style={{ display: 'block' }} />
export const folderPlus = (
  <svg width="34" height="34" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.7" strokeLinecap="round" strokeLinejoin="round">
    <path d="M3 7.5A2.5 2.5 0 0 1 5.5 5h3.6l2 2.2h7.4A2.5 2.5 0 0 1 21 9.7v7.8a2.5 2.5 0 0 1-2.5 2.5h-13A2.5 2.5 0 0 1 3 17.5z" />
    <path d="M12 11v5M9.5 13.5h5" />
  </svg>
)
export const file = (
  <svg width="30" height="30" viewBox="0 0 24 24" {...line} strokeWidth="1.4">
    <path d="M14 3H7a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h10a2 2 0 0 0 2-2V8z" />
    <path d="M14 3v5h5M9 13h6M9 17h4" />
  </svg>
)
export const more = (
  <svg width="30" height="30" viewBox="0 0 24 24" fill="currentColor">
    <circle cx="5.5" cy="12" r="1.7" /><circle cx="12" cy="12" r="1.7" /><circle cx="18.5" cy="12" r="1.7" />
  </svg>
)
export const chevron = (
  <svg width="12" height="12" viewBox="0 0 24 24" {...line} strokeWidth="2.4">
    <path d="m6 9 6 6 6-6" />
  </svg>
)
export const arrow = (
  <svg width="16" height="16" viewBox="0 0 24 24" {...line} strokeWidth="2.2">
    <path d="M5 12h14M13 6l6 6-6 6" />
  </svg>
)
export const sys = (
  <svg width="30" height="30" viewBox="0 0 24 24" {...line} strokeWidth="1.2">
    <path d="M12 3 4 7.5v9L12 21l8-4.5v-9z" />
    <path d="M4 7.5 12 12l8-4.5M12 12v9" />
  </svg>
)
export const usb = (
  <svg width="30" height="30" viewBox="0 0 24 24" {...line} strokeWidth="1.2">
    <rect x="7" y="9" width="10" height="13" rx="2" />
    <path d="M9 9V3h6v6" />
  </svg>
)
export const bolt = (
  <svg width="30" height="30" viewBox="0 0 24 24" {...line} strokeWidth="1.2">
    <path d="M13 2 4 14h7l-1 8 9-12h-7z" />
  </svg>
)
export const tick = (
  <svg width="11" height="11" viewBox="0 0 24 24" {...line} strokeWidth="3.5">
    <path d="M5 12.5l4.5 4.5L19 7.5" />
  </svg>
)
export const check = (
  <svg width="15" height="15" viewBox="0 0 24 24" {...line} strokeWidth="2.6">
    <path d="M5 12.5l4.5 4.5L19 7.5" />
  </svg>
)
export const okBig = (
  <svg width="34" height="34" viewBox="0 0 24 24" {...line} strokeWidth="2.2">
    <path d="M5 12.5l4.5 4.5L19 7.5" />
  </svg>
)
export const xBig = (
  <svg width="30" height="30" viewBox="0 0 24 24" {...line} strokeWidth="2">
    <path d="M7 7l10 10M17 7 7 17" />
  </svg>
)
export const warn = (
  <svg width="22" height="22" viewBox="0 0 24 24" {...line} strokeWidth="1.8">
    <path d="M12 4 2.5 20h19z" />
    <path d="M12 10v4M12 17h.01" />
  </svg>
)
export const usbBig = (
  <svg width="44" height="44" viewBox="0 0 24 24" {...line} strokeWidth="1">
    <rect x="7" y="9" width="10" height="13" rx="2" />
    <path d="M9 9V3h6v6" />
  </svg>
)
export const usbSmall = (
  <svg width="20" height="20" viewBox="0 0 24 24" {...line} strokeWidth="1.4">
    <rect x="7" y="9" width="10" height="13" rx="2" />
    <path d="M9 9V3h6v6" />
  </svg>
)
// the USB trident
export const usbMark = (
  <svg width="26" height="26" viewBox="0 0 24 24" {...line} strokeWidth="1.6">
    <path d="M12 2.5v17" />
    <path d="M9.8 5 12 2.5 14.2 5" />
    <path d="M12 15.5 7 12.5V9.5" />
    <path d="M12 13.5l5-3V8" />
    <circle cx="7" cy="8.6" r="1" fill="currentColor" />
    <rect x="16" y="6.4" width="2" height="2" fill="currentColor" stroke="none" />
    <circle cx="12" cy="20.5" r="1.6" fill="currentColor" />
  </svg>
)
export const sd = (
  <svg width="20" height="20" viewBox="0 0 24 24" {...line} strokeWidth="1.4">
    <path d="M6 3h9l4 4v14H6z" />
  </svg>
)
export const search = (
  <svg width="16" height="16" viewBox="0 0 24 24" {...line} strokeWidth="2">
    <circle cx="11" cy="11" r="7" /><path d="m20 20-3.5-3.5" />
  </svg>
)
export const close = (
  <svg width="18" height="18" viewBox="0 0 24 24" {...line} strokeWidth="1.8">
    <path d="M6 6l12 12M18 6 6 18" />
  </svg>
)
