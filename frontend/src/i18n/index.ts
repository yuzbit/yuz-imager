import en, { type Dict } from './en'
import zh from './zh'

const lang = (navigator.language || 'en').toLowerCase()

export const t: Dict = lang.startsWith('zh') ? zh : en

export function fill(s: string, v: Record<string, string>) {
  return s.replace(/\{(\w+)\}/g, (_, k) => v[k] ?? '')
}

export function errText(code: unknown) {
  // Wails rejects a failed call with an Error, whose text is the code; String() of it adds "Error: "
  const c = (code instanceof Error ? code.message : String(code ?? 'failed')).replace(/^Error: /, '')
  return t.err[c] ?? t.err.failed
}
