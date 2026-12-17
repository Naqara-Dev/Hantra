import { test } from 'node:test'
import assert from 'node:assert/strict'
import { parseDotenv, parseJSON, toDotenv, toJSON, validateRows, STORED, type EnvRow } from '../src/lib/envtext.ts'

const prev: EnvRow[] = [
  { key: 'NODE_ENV', value: 'production', secret: false, keep: false, hint: '' },
  { key: 'DATABASE_URL', value: '', secret: true, keep: true, hint: 'ab12' },
]

function ok<T extends { ok: boolean }>(r: T): Extract<T, { ok: true }> {
  assert.equal(r.ok, true, JSON.stringify(r))
  return r as Extract<T, { ok: true }>
}
function issue(r: { ok: boolean; issue?: unknown }) {
  assert.equal(r.ok, false)
  return (r as { issue: { kind: string; line?: number; col?: number; key?: string } }).issue
}

test('round trip through .env keeps stored secrets as references', () => {
  const text = toDotenv(prev)
  assert.match(text, /# @secret\nDATABASE_URL=\(stored\)/)
  const back = ok(parseDotenv(text, prev)).rows
  assert.deepEqual(back, prev)
})

test('round trip through JSON', () => {
  const rows: EnvRow[] = [...prev, { key: 'MULTI', value: 'a\n"b"\\c', secret: false, keep: false, hint: '' }]
  const back = ok(parseJSON(toJSON(rows), rows)).rows
  const norm = (l: EnvRow[]) => l.map((r) => [r.key, r.value, r.secret, r.keep]).sort()
  assert.deepEqual(norm(back), norm(rows))
})

test('.env quoting survives special values', () => {
  const rows: EnvRow[] = [
    { key: 'A', value: 'has space # and hash', secret: false, keep: false, hint: '' },
    { key: 'B', value: 'line1\nline2', secret: false, keep: false, hint: '' },
    { key: 'C', value: 'quote " and \\ backslash', secret: false, keep: false, hint: '' },
    { key: 'D', value: '', secret: false, keep: false, hint: '' },
    { key: 'E', value: STORED, secret: false, keep: false, hint: '' },
    { key: 'F', value: 'new-secret', secret: true, keep: false, hint: '' },
  ]
  const back = ok(parseDotenv(toDotenv(rows), [])).rows
  const norm = (l: EnvRow[]) => l.map((r) => [r.key, r.value, r.secret]).sort()
  assert.deepEqual(norm(back), norm(rows))
})

test('.env parsing accepts common syntax', () => {
  const r = ok(parseDotenv('\ufeff# c\nexport PORT=4000\nURL=https://x.y # note\nQ=\'single #\'\nM="a\nb"\r\n', [])).rows
  assert.deepEqual(r.map((x) => [x.key, x.value]), [['PORT', '4000'], ['URL', 'https://x.y'], ['Q', 'single #'], ['M', 'a\nb']])
})

test('.env errors point at the line', () => {
  assert.deepEqual(issue(parseDotenv('A=1\njust text\n', [])), { kind: 'noEquals', line: 2 })
  assert.equal(issue(parseDotenv('A=1\n1BAD=2', [])).kind, 'badName')
  assert.equal(issue(parseDotenv('A=1\n1BAD=2', [])).line, 2)
  assert.equal(issue(parseDotenv('A-B=1', [])).kind, 'badName')
  assert.equal(issue(parseDotenv('HANTRA_SSH_KEY=1', [])).kind, 'reserved')
  assert.equal(issue(parseDotenv('KAMAL_X=1', [])).kind, 'reserved')
  assert.deepEqual(issue(parseDotenv('A=1\nA=2', [])), { kind: 'duplicate', key: 'A', line: 2 })
  assert.deepEqual(issue(parseDotenv('A="open\nB=2', [])), { kind: 'unclosedQuote', line: 1 })
  assert.equal(issue(parseDotenv('A="x" junk', [])).kind, 'syntax')
  assert.equal(issue(parseDotenv('=value', [])).kind, 'emptyName')
  assert.deepEqual(issue(parseDotenv('# @secret\nNEW=(stored)', prev)), { kind: 'notStored', key: 'NEW', line: 2 })
  assert.deepEqual(issue(parseDotenv('# @secret\nS=', prev)), { kind: 'emptySecret', key: 'S' })
  assert.equal(issue(parseDotenv('A=' + 'x'.repeat(70000), [])).kind, 'tooLong')
})

test('a secret placeholder without @secret is a plain value', () => {
  const r = ok(parseDotenv('DATABASE_URL=(stored)', prev)).rows
  assert.deepEqual(r[0], { key: 'DATABASE_URL', value: STORED, secret: false, keep: false, hint: '' })
})

test('JSON errors', () => {
  const s = issue(parseJSON('{\n  "env": {\n    "A": "1",\n  }\n}', []))
  assert.equal(s.kind, 'syntax')
  assert.ok((s.line ?? 0) >= 3)
  assert.equal(issue(parseJSON('[]', [])).kind, 'badShape')
  assert.equal(issue(parseJSON('null', [])).kind, 'badShape')
  assert.equal(issue(parseJSON('"text"', [])).kind, 'badShape')
  assert.equal(issue(parseJSON('{"env": []}', [])).kind, 'badShape')
  assert.equal(issue(parseJSON('{"env": {"A": {"x": 1}}}', [])).kind, 'badValue')
  assert.equal(issue(parseJSON('{"env": {"A": null}}', [])).kind, 'badValue')
  assert.equal(issue(parseJSON('{"env": {"A": "1"}, "secret": {"A": "2"}}', [])).kind, 'duplicate')
  assert.equal(issue(parseJSON('{"env": {"bad name": "1"}}', [])).kind, 'badName')
  assert.equal(issue(parseJSON('{"secret": {"NEW": "(stored)"}}', prev)).kind, 'notStored')
  assert.equal(issue(parseJSON('{"secret": {"S": ""}}', prev)).kind, 'emptySecret')
})

test('JSON accepts a flat object and scalar values', () => {
  const r = ok(parseJSON('{"PORT": 3000, "DEBUG": false, "NAME": "x"}', [])).rows
  assert.deepEqual(r.map((x) => [x.key, x.value, x.secret]), [['PORT', '3000', false], ['DEBUG', 'false', false], ['NAME', 'x', false]])
  assert.deepEqual(ok(parseJSON('{}', [])).rows, [])
})

test('validateRows flags every blocking problem', () => {
  const rows: EnvRow[] = [
    { key: 'OK', value: '1', secret: false, keep: false, hint: '' },
    { key: 'OK', value: '2', secret: false, keep: false, hint: '' },
    { key: '9X', value: '', secret: false, keep: false, hint: '' },
    { key: 'S', value: '', secret: true, keep: false, hint: '' },
    { key: '', value: 'orphan', secret: false, keep: false, hint: '' },
    { key: '', value: '', secret: false, keep: false, hint: '' },
    { key: 'KEPT', value: '', secret: true, keep: true, hint: 'x' },
  ]
  assert.deepEqual(validateRows(rows).map((i) => i.kind), ['duplicate', 'badName', 'emptySecret', 'emptyName'])
})
