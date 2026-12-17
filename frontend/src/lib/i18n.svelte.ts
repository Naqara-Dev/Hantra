import en from '../../messages/en.json'
import id from '../../messages/id.json'

export type Locale = 'id' | 'en'
export type MessageKey = keyof typeof en

const catalogs: Record<Locale, Record<string, string>> = { en, id }

const state = $state<{ locale: Locale }>({ locale: 'en' })

export const i18n = {
  get locale() {
    return state.locale
  },
  set(locale: Locale) {
    state.locale = locale
    document.documentElement.lang = locale
  },
}

function interpolate(text: string, params?: Record<string, unknown>) {
  if (!params) return text
  return text.replace(/\{(\w+)\}/g, (m, k) => (params[k] === undefined || params[k] === null ? m : String(params[k])))
}

/** Translate a known key. */
export function t(key: MessageKey, params?: Record<string, unknown>): string {
  const text = catalogs[state.locale][key] ?? catalogs.en[key] ?? key
  return interpolate(text, params)
}

/** Translate a key built at runtime (error codes, stages). */
export function tk(key: string, params?: Record<string, unknown>, fallback?: string): string {
  const text = catalogs[state.locale][key] ?? catalogs.en[key]
  if (text === undefined) return fallback ?? key
  return interpolate(text, params)
}

export function has(key: string): boolean {
  return key in catalogs.en
}

const tag = () => (state.locale === 'id' ? 'id-ID' : 'en-GB')

export function fmtDate(ms: number): string {
  if (!ms) return ''
  return new Intl.DateTimeFormat(tag(), { dateStyle: 'medium', timeStyle: 'short' }).format(new Date(ms))
}

export function fmtRelative(ms: number): string {
  if (!ms) return ''
  const diff = (ms - Date.now()) / 1000
  const rtf = new Intl.RelativeTimeFormat(tag(), { numeric: 'auto' })
  const abs = Math.abs(diff)
  if (abs < 45) return rtf.format(Math.round(diff), 'second')
  if (abs < 3600) return rtf.format(Math.round(diff / 60), 'minute')
  if (abs < 86400) return rtf.format(Math.round(diff / 3600), 'hour')
  if (abs < 86400 * 30) return rtf.format(Math.round(diff / 86400), 'day')
  return new Intl.DateTimeFormat(tag(), { dateStyle: 'medium' }).format(new Date(ms))
}

export function fmtDuration(ms: number): string {
  if (ms < 0 || !Number.isFinite(ms)) return ''
  const s = Math.round(ms / 1000)
  if (s < 60) return new Intl.NumberFormat(tag(), { style: 'unit', unit: 'second', unitDisplay: 'narrow' }).format(s)
  const m = Math.floor(s / 60)
  const r = s % 60
  return `${new Intl.NumberFormat(tag(), { style: 'unit', unit: 'minute', unitDisplay: 'narrow' }).format(m)} ${r}s`
}

export function fmtMB(mb: number): string {
  if (!mb) return '0'
  const nf = (v: number, unit: string) =>
    new Intl.NumberFormat(tag(), { style: 'unit', unit, unitDisplay: 'short', maximumFractionDigits: 1 }).format(v)
  return mb >= 1024 ? nf(mb / 1024, 'gigabyte') : nf(mb, 'megabyte')
}

export function fmtNumber(n: number): string {
  return new Intl.NumberFormat(tag()).format(n)
}

/** Translate in a specific locale, for the language picker. */
export function tIn(locale: Locale, key: MessageKey): string {
  return catalogs[locale][key] ?? catalogs.en[key]
}
