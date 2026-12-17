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

test('image references', () => {
  const sha = '0123456789abcdef'.repeat(4)
  for (const i of ['nginx', 'nginx:1.27.3', 'n8nio/n8n:1.80.0', ' ghcr.io/org/app:1.2.3 ', 'localhost:5000/team/app:dev',
    'registry.example.com:8443/a/b/c:v1', `library/postgres@sha256:${sha}`, `ghcr.io/org/app:1.0@sha256:${sha}`, 'my_org/my-app__x:latest', '[::1]:5000/app:1'])
    assert.equal(r(v.image(i)), 'ok', i)
  const bad: [string, string, string?][] = [
    ['', 'required'], ['  ', 'required'], ['Nginx', 'format', 'image'], ['Org/app:1', 'format', 'image'], ['ghcr.io/Org/app', 'format', 'image'],
    ['https://ghcr.io/org/app', 'format', 'imageScheme'], ['ghcr.io/org/app 1.0', 'whitespace'], ['user:pass@ghcr.io/org/app', 'format', 'imageCredentials'],
    ['app@sha256:abc', 'format'], ['app:', 'format'], ['app:-bad', 'format'], ['app:.bad', 'format'], [':tag', 'format'], ['/app', 'format'],
    ['app/', 'format'], ['a//b', 'format'], ['-app', 'format'], ['app-', 'format'], ['ghcr.io:99999/app', 'format'], ['ghcr.io:0/app', 'format'],
    ['app;rm -rf /', 'whitespace'], ['app$(id)', 'format'], ['app\nFROM evil', 'controlChars'], ['app:1\u0000', 'controlChars'], ['app:x/y', 'format'],
  ]
  for (const [i, want, hint] of bad) {
    const got = v.image(i)
    assert.equal(r(got), want, JSON.stringify(i))
    if (hint) assert.equal(got?.params?.hint, hint, JSON.stringify(i))
  }
  assert.notEqual(r(v.image('a' + '/abcdefghij'.repeat(30))), 'ok')
})
