// Client side mirror of internal/validate. The backend is the authority; this
// only lets forms show the problem while typing instead of after submit.
// Each check returns null when fine, or { reason, params } like INVALID_INPUT.

export type Issue = { reason: string; params?: Record<string, string> } | null

const fail = (reason: string, params?: Record<string, string>): Issue => ({ reason, params })

// eslint-disable-next-line no-control-regex
const CONTROL = /[\u0000-\u001f\u007f-\u009f\u2028\u2029\ufeff]/
const LABEL = /^[a-zA-Z0-9]([a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?$/
const IPV4 = /^(25[0-5]|2[0-4]\d|1\d\d|[1-9]?\d)(\.(25[0-5]|2[0-4]\d|1\d\d|[1-9]?\d)){3}$/

function isHostname(h: string) {
  return h.length > 0 && h.length <= 253 && h.split('.').every((l) => LABEL.test(l))
}

function isIPv6(s: string) {
  if (!s.includes(':') || !/^[0-9a-fA-F:.]+$/.test(s)) return false
  try {
    new URL(`http://[${s}]/`)
    return true
  } catch {
    return false
  }
}

export function text(s: string, max: number): Issue {
  s = s.trim()
  if (!s) return fail('required')
  if (CONTROL.test(s)) return fail('controlChars')
  if ([...s].length > max) return fail('tooLong', { max: String(max) })
  return null
}

export function host(s: string): Issue {
  s = s.trim()
  if (!s) return fail('required')
  if (CONTROL.test(s)) return fail('controlChars')
  if (/[ \t]/.test(s)) return fail('whitespace')
  if (s.includes('://')) return fail('scheme')
  if (s.startsWith('-') || /[/@?#\\'"`$;&|<>(){}*,]/.test(s)) return fail('format')
  if (s.startsWith('[') && s.endsWith(']')) s = s.slice(1, -1)
  if (IPV4.test(s)) return s === '0.0.0.0' || Number(s.split('.')[0]) >= 224 ? fail('format') : null
  if (isIPv6(s)) return s === '::' ? fail('format') : null
  const h = s.toLowerCase().replace(/\.$/, '')
  if (h.includes(':') || !isHostname(h)) return fail('format')
  if (/^\d+$/.test(h.slice(h.lastIndexOf('.') + 1))) return fail('format')
  return null
}

export function port(v: number | string): Issue {
  const s = String(v).trim()
  if (!s) return fail('required')
  const n = Number(s)
  if (!/^\d+$/.test(s)) return fail('format')
  if (n < 1 || n > 65535) return fail('range', { min: '1', max: '65535' })
  return null
}

export function user(s: string): Issue {
  s = s.trim()
  if (!s) return fail('required')
  return /^[a-zA-Z_][a-zA-Z0-9._-]{0,31}$/.test(s) ? null : fail('format')
}

/** Strips a pasted scheme and trailing slash like the backend does. */
export function normDomain(s: string) {
  s = s.trim().toLowerCase()
  for (const p of ['https://', 'http://']) if (s.startsWith(p)) s = s.slice(p.length).replace(/\/$/, '')
  return s.replace(/\.$/, '')
}

export function domain(raw: string): Issue {
  if (!raw.trim()) return null
  if (CONTROL.test(raw)) return fail('controlChars')
  const s = normDomain(raw)
  if (s.includes('://')) return fail('scheme')
  if (/[ \t]/.test(s)) return fail('whitespace')
  if (/[/:@?#*_]/.test(s)) return fail('format')
  if (IPV4.test(s)) return fail('format', { hint: 'ip' })
  if (/[^\x00-\x7f]/.test(s)) return fail('format', { hint: 'punycode' })
  if (!s.includes('.') || !isHostname(s)) return fail('format')
  const tld = s.slice(s.lastIndexOf('.') + 1)
  if (tld.length < 2 || /^\d+$/.test(tld)) return fail('format')
  return null
}

export function healthPath(raw: string): Issue {
  let s = raw.trim()
  if (!s) return null
  if (!s.startsWith('/')) s = '/' + s
  if (s.length > 256) return fail('tooLong', { max: '256' })
  if (s.includes('//') || s.includes('..') || !/^\/[A-Za-z0-9._~!$&'()*+,;=:@%/-]*$/.test(s)) return fail('format')
  return null
}

export function serviceName(s: string): Issue {
  s = s.trim()
  if (!s) return fail('required')
  if (!/^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$/.test(s)) return fail('format')
  if (['kamal', 'kamal-proxy', 'proxy', 'hantra'].includes(s)) return fail('reserved')
  return null
}

export function branch(s: string): Issue {
  s = s.trim()
  if (!s) return null
  if (
    s.length > 255 || s.startsWith('-') || s.startsWith('/') || s.endsWith('/') || s.endsWith('.') || s.endsWith('.lock') ||
    s.includes('..') || s.includes('//') || s.includes('@{') || s === '@' || /[\s~^:?*[\\\x00-\x1f\x7f]/.test(s) ||
    s.split('/').some((p) => p.startsWith('.'))
  ) return fail('format')
  return null
}

const IMG_DOMAIN_PART = '[a-zA-Z0-9](?:[a-zA-Z0-9-]*[a-zA-Z0-9])?'
const IMG_DOMAIN = `(?:${IMG_DOMAIN_PART}(?:\\.${IMG_DOMAIN_PART})*|\\[[0-9a-fA-F:]+\\])(?::[0-9]{1,5})?`
const IMG_PATH = '[a-z0-9]+(?:(?:[._]|__|-+)[a-z0-9]+)*'
const IMAGE = new RegExp(
  `^(?:(${IMG_DOMAIN})/)?(${IMG_PATH}(?:/${IMG_PATH})*)(?::([A-Za-z0-9_][A-Za-z0-9_.-]{0,127}))?(?:@(sha256:[a-f0-9]{64}|sha512:[a-f0-9]{128}))?$`,
)
const IMG_PATH_ONLY = new RegExp(`^${IMG_PATH}$`)

/** A prebuilt image such as ghcr.io/org/app:1.2.3 (mirrors validate.ImageRef). */
export function image(raw: string): Issue {
  const s = raw.trim()
  if (!s) return fail('required')
  if (CONTROL.test(s)) return fail('controlChars')
  if (/[ \t]/.test(s)) return fail('whitespace')
  if (s.includes('://')) return fail('format', { hint: 'imageScheme' })
  if (s.length > 512) return fail('tooLong', { max: '512' })
  const at = s.indexOf('@')
  if (at >= 0 && !/^sha(256|512):/.test(s.slice(at + 1))) return fail('format', { hint: 'imageCredentials' })
  const m = s.match(IMAGE)
  if (!m) return fail('format', { hint: 'image' })
  const domain = m[1] ?? ''
  const path = m[2]
  if (domain && !/[.:[]/.test(domain) && domain !== 'localhost' && !IMG_PATH_ONLY.test(domain)) return fail('format', { hint: 'image' })
  const colon = domain.lastIndexOf(':')
  if (colon > 0 && !domain.endsWith(']')) {
    const n = Number(domain.slice(colon + 1))
    if (!Number.isInteger(n) || n < 1 || n > 65535) return fail('format', { hint: 'image' })
  }
  if (domain.length + 1 + path.length > 255) return fail('tooLong', { max: '255' })
  return null
}
