import { test } from 'node:test'
import assert from 'node:assert/strict'
import * as v from '../src/lib/validate.ts'

const r = (i: v.Issue) => i?.reason ?? 'ok'

test('host accepts addresses and hostnames', () => {
  for (const h of ['203.0.113.10', 'vps.example.com', '[2001:db8::1]', '2001:db8::1', 'Server-1.Local', 'srv.'])
    assert.equal(r(v.host(h)), 'ok', h)
})

test('host rejects everything risky', () => {
  const cases: [string, string][] = [
    ['', 'required'], ['   ', 'required'], ['ssh://host', 'scheme'], ['root@host', 'format'], ['host/path', 'format'],
    ['-oProxyCommand=x', 'format'], ['a;rm -rf', 'whitespace'], ['a;b', 'format'], ['h$(x)', 'format'], ['h`x`', 'format'],
    ['0.0.0.0', 'format'], ['224.0.0.1', 'format'], ['1.2.3', 'format'], ['999.1.1.1', 'format'], ['host:22', 'format'],
    ['a\u0000b', 'controlChars'], ['a\nb', 'controlChars'], ['ex_ample.com', 'format'], ['-a.com', 'format'], ['a..b', 'format'],
    ['::', 'format'],
  ]
  for (const [h, want] of cases) assert.equal(r(v.host(h)), want, JSON.stringify(h))
})

test('port and user', () => {
  assert.equal(r(v.port(22)), 'ok')
  assert.equal(r(v.port('')), 'required')
  assert.equal(r(v.port(0)), 'range')
  assert.equal(r(v.port(65536)), 'range')
  assert.equal(r(v.port('2.5')), 'format')
  assert.equal(r(v.port('-1')), 'format')
  assert.equal(r(v.user('deploy')), 'ok')
  assert.equal(r(v.user('_svc.x-1')), 'ok')
  for (const u of ['1abc', 'a b', 'root;id', 'a'.repeat(33), '-x']) assert.equal(r(v.user(u)), 'format', u)
})

test('domain', () => {
  for (const d of ['', 'toko.example.id', 'https://toko.example.id/', 'A.B.co', 'xn--bcher-kva.de']) assert.equal(r(v.domain(d)), 'ok', d)
  assert.deepEqual(v.domain('203.0.113.1'), { reason: 'format', params: { hint: 'ip' } })
  assert.deepEqual(v.domain('bücher.de'), { reason: 'format', params: { hint: 'punycode' } })
  for (const d of ['localhost', 'example.com:8080', 'example.com/path', '*.example.com', 'a_b.com', 'example.1', 'example.c', 'ftp://x.com'])
    assert.notEqual(r(v.domain(d)), 'ok', d)
})

test('health path, service name, branch', () => {
  for (const p of ['', '/', '/up', 'healthz', '/api/v1/health']) assert.equal(r(v.healthPath(p)), 'ok', p)
  for (const p of ['/a b', '//x', '/../etc', '/a?b#c', '/' + 'x'.repeat(300)]) assert.notEqual(r(v.healthPath(p)), 'ok', p)
  assert.equal(r(v.serviceName('toko-kopi')), 'ok')
  for (const s of ['', 'Toko', '-a', 'a-', 'a_b', 'kamal-proxy', 'hantra']) assert.notEqual(r(v.serviceName(s)), 'ok', s)
  for (const b of ['', 'main', 'release/1.2', 'feat/x-y']) assert.equal(r(v.branch(b)), 'ok', b)
  for (const b of ['-x', 'a..b', 'a b', 'a~1', 'a^', 'a:b', 'x.lock', 'a/.b', '/a', 'a/', '@', 'a@{1}', 'a\\b']) assert.equal(r(v.branch(b)), 'format', b)
})
