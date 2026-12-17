// Converts the env editor rows to and from .env text and JSON, with errors
// that point at a line and column. Stored secrets are never sent to the UI,
// so they appear as the STORED placeholder; leaving it keeps the value.

export interface EnvRow {
  key: string
  value: string
  secret: boolean
  /** Stored in the vault; value not loaded. */
  keep: boolean
  hint: string
  revealed?: string
}

export const STORED = '(stored)'

export type EnvIssue =
  | { kind: 'syntax'; line: number; col: number }
  | { kind: 'noEquals'; line: number }
  | { kind: 'badName'; line?: number; key: string }
  | { kind: 'reserved'; line?: number; key: string }
  | { kind: 'duplicate'; line?: number; key: string }
  | { kind: 'unclosedQuote'; line: number }
  | { kind: 'notStored'; line?: number; key: string }
  | { kind: 'emptySecret'; key: string }
  | { kind: 'emptyName'; line?: number }
  | { kind: 'badValue'; key: string }
  | { kind: 'badShape' }
  | { kind: 'tooLong'; key: string }

const NAME = /^[A-Za-z_][A-Za-z0-9_]*$/
const MAX_VALUE = 64 * 1024

export function nameIssue(key: string): EnvIssue | null {
  if (!key) return { kind: 'emptyName' }
  if (key.length > 128 || !NAME.test(key)) return { kind: 'badName', key }
  if (/^(HANTRA_|KAMAL_)/i.test(key)) return { kind: 'reserved', key }
  return null
}

export function looksSecret(key: string) {
  if (/^(NEXT_PUBLIC_|VITE_|PUBLIC_|REACT_APP_|NUXT_PUBLIC_)/.test(key)) return false
  return /(SECRET|TOKEN|PASSWORD|PASSWD|PRIVATE|API_KEY|APIKEY|_KEY|DATABASE_URL|DSN|CREDENTIAL|AUTH)/i.test(key)
}

/** Problems that block saving, in row order. */
export function validateRows(rows: EnvRow[]): EnvIssue[] {
  const out: EnvIssue[] = []
  const seen = new Set<string>()
  for (const r of rows) {
    const key = r.key.trim()
    if (!key && !r.value && !r.keep) continue
    const n = nameIssue(key)
    if (n) {
      out.push(n)
      continue
    }
    if (seen.has(key)) out.push({ kind: 'duplicate', key })
    seen.add(key)
    if (r.secret && !r.keep && r.value === '') out.push({ kind: 'emptySecret', key })
    if (r.value.length > MAX_VALUE) out.push({ kind: 'tooLong', key })
    if (r.value.includes('\u0000')) out.push({ kind: 'badValue', key })
  }
  return out
}

function quote(v: string): string {
  if (v === '') return ''
  if (/^[A-Za-z0-9_./:@%+,=~-]+$/.test(v) && v !== STORED) return v
  return '"' + v.replace(/\\/g, '\\\\').replace(/"/g, '\\"').replace(/\n/g, '\\n').replace(/\r/g, '\\r') + '"'
}

export function toDotenv(rows: EnvRow[]): string {
  const clear = rows.filter((r) => r.key && !r.secret)
  const secret = rows.filter((r) => r.key && r.secret)
  const lines: string[] = []
  for (const r of clear) lines.push(`${r.key}=${quote(r.value)}`)
  if (clear.length && secret.length) lines.push('')
  for (const r of secret) {
    lines.push('# @secret')
    lines.push(`${r.key}=${r.keep ? STORED : quote(r.value)}`)
  }
  return lines.join('\n') + (lines.length ? '\n' : '')
}

export function toJSON(rows: EnvRow[]): string {
  const env: Record<string, string> = {}
  const secret: Record<string, string> = {}
  for (const r of rows) {
    if (!r.key) continue
    if (r.secret) secret[r.key] = r.keep ? STORED : r.value
    else env[r.key] = r.value
  }
  return JSON.stringify({ env, secret }, null, 2) + '\n'
}

type Parsed = { ok: true; rows: EnvRow[] } | { ok: false; issue: EnvIssue }

/** Builds rows, keeping vault references for secrets left as STORED. */
function finish(entries: { key: string; value: string; secret: boolean; line?: number }[], previous: EnvRow[]): Parsed {
  const stored = new Map(previous.filter((r) => r.keep).map((r) => [r.key, r]))
  const seen = new Set<string>()
  const rows: EnvRow[] = []
  for (const e of entries) {
    const n = nameIssue(e.key)
    if (n) return { ok: false, issue: { ...n, line: e.line } as EnvIssue }
    if (seen.has(e.key)) return { ok: false, issue: { kind: 'duplicate', key: e.key, line: e.line } }
    seen.add(e.key)
    if (e.value.length > MAX_VALUE) return { ok: false, issue: { kind: 'tooLong', key: e.key } }
    if (e.secret && e.value === STORED) {
      const prev = stored.get(e.key)
      if (!prev) return { ok: false, issue: { kind: 'notStored', key: e.key, line: e.line } }
      rows.push({ key: e.key, value: '', secret: true, keep: true, hint: prev.hint })
      continue
    }
    if (e.secret && e.value === '') return { ok: false, issue: { kind: 'emptySecret', key: e.key } }
    rows.push({ key: e.key, value: e.value, secret: e.secret, keep: false, hint: '' })
  }
  return { ok: true, rows }
}

export function parseDotenv(text: string, previous: EnvRow[]): Parsed {
  const lines = text.replace(/\r\n?/g, '\n').replace(/^\ufeff/, '').split('\n')
  const entries: { key: string; value: string; secret: boolean; line: number }[] = []
  let nextSecret = false
  for (let i = 0; i < lines.length; i++) {
    const lineNo = i + 1
    const raw = lines[i]
    const line = raw.trim()
    if (!line) continue
    if (line.startsWith('#')) {
      if (/^#\s*@secret\s*$/i.test(line)) nextSecret = true
      continue
    }
    const body = line.replace(/^export\s+/, '')
    const eq = body.indexOf('=')
    if (eq < 0) return { ok: false, issue: { kind: 'noEquals', line: lineNo } }
    const key = body.slice(0, eq).trim()
    let v = body.slice(eq + 1).trim()
    if (v.startsWith('"') || v.startsWith("'")) {
      const q = v[0]
      let acc = v.slice(1)
      let start = i
      // Find the closing quote, allowing values over several lines.
      for (;;) {
        const end = findClose(acc, q)
        if (end >= 0) {
          const rest = acc.slice(end + 1).trim()
          if (rest && !rest.startsWith('#')) return { ok: false, issue: { kind: 'syntax', line: i + 1, col: raw.length - rest.length + 1 } }
          acc = acc.slice(0, end)
          break
        }
        if (i + 1 >= lines.length) return { ok: false, issue: { kind: 'unclosedQuote', line: start + 1 } }
        i++
        acc += '\n' + lines[i]
      }
      v = q === '"' ? unescape(acc) : acc
    } else {
      const hash = v.search(/\s#/)
      if (hash >= 0) v = v.slice(0, hash).trim()
    }
    entries.push({ key, value: v, secret: nextSecret, line: lineNo })
    nextSecret = false
  }
  return finish(entries, previous)
}

function findClose(s: string, q: string): number {
  for (let i = 0; i < s.length; i++) {
    if (s[i] === '\\' && q === '"') {
      i++
      continue
    }
    if (s[i] === q) return i
  }
  return -1
}

function unescape(s: string): string {
  return s.replace(/\\(.)/g, (_, c: string) => (c === 'n' ? '\n' : c === 'r' ? '\r' : c === 't' ? '\t' : c))
}

function posToLineCol(text: string, pos: number) {
  const before = text.slice(0, pos)
  const line = before.split('\n').length
  return { line, col: pos - before.lastIndexOf('\n') }
}

export function parseJSON(text: string, previous: EnvRow[]): Parsed {
  let data: unknown
  try {
    data = JSON.parse(text)
  } catch (e) {
    const msg = String((e as Error).message)
    const m = msg.match(/line (\d+) column (\d+)/) ?? null
    if (m) return { ok: false, issue: { kind: 'syntax', line: Number(m[1]), col: Number(m[2]) } }
    const p = msg.match(/position (\d+)/)
    const { line, col } = posToLineCol(text, p ? Number(p[1]) : text.length)
    return { ok: false, issue: { kind: 'syntax', line, col } }
  }
  if (!data || typeof data !== 'object' || Array.isArray(data)) return { ok: false, issue: { kind: 'badShape' } }
  const obj = data as Record<string, unknown>
  const keys = Object.keys(obj)
  const structured = keys.length > 0 && keys.every((k) => k === 'env' || k === 'secret')
  const groups: [Record<string, unknown>, boolean][] = []
  if (structured) {
    for (const [name, secret] of [['env', false], ['secret', true]] as const) {
      const g = obj[name]
      if (g === undefined) continue
      if (!g || typeof g !== 'object' || Array.isArray(g)) return { ok: false, issue: { kind: 'badShape' } }
      groups.push([g as Record<string, unknown>, secret])
    }
  } else {
    // A flat object of plain variables also works.
    groups.push([obj, false])
  }
  const entries: { key: string; value: string; secret: boolean }[] = []
  for (const [g, secret] of groups) {
    for (const [key, val] of Object.entries(g)) {
      if (typeof val === 'string') entries.push({ key, value: val, secret })
      else if (typeof val === 'number' || typeof val === 'boolean') entries.push({ key, value: String(val), secret })
      else return { ok: false, issue: { kind: 'badValue', key } }
    }
  }
  return finish(entries, previous)
}
