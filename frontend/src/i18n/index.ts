import en, { type Dict } from './en'
import zh from './zh'

const lang = (navigator.language || 'en').toLowerCase()

// the app's own window on Windows is WebView2, whose user agent names Windows
const onWindows = navigator.userAgent.includes('Windows')
const dict: Dict = lang.startsWith('zh') ? zh : en

export const t: Dict = onWindows ? { ...dict, ...dict.windows } : dict

export function fill(s: string, v: Record<string, string>) {
  return s.replace(/\{(\w+)\}/g, (_, k) => v[k] ?? '')
}

export function errText(code: unknown) {
  // Wails rejects a failed call with an Error, whose text is the code; String() of it adds "Error: "
  const c = (code instanceof Error ? code.message : String(code ?? 'failed')).replace(/^Error: /, '')
  return t.err[c] ?? t.err.failed
}
