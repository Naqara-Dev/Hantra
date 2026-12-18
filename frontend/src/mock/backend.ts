// Dev-only fake backend for `npm run dev:mock`. Never bundled in production.
// Add ?fresh to the URL to start from onboarding, ?fail to make deploys fail,
// ?theme=light to force the light theme, ?dockerdown to start with Docker stopped.
import { Events } from './runtime'
import { image as validateImage } from '../lib/validate'

let dockerDown = new URLSearchParams(location.search).has('dockerdown')
const now = Date.now()
const min = 60_000
const fresh = new URLSearchParams(location.search).has('fresh')
let seq = 100
const id = () => (seq++).toString(16).padStart(16, '0')
const wait = (ms: number) => new Promise((r) => setTimeout(r, ms))

const STAGES = ['prepare', 'build', 'push', 'run', 'health', 'done']
const stagesDone = (t: number) => STAGES.map((key, i) => ({ key, status: 'done', startedAt: t + i * 20_000, finishedAt: t + (i + 1) * 20_000 }))

const db = {
  settings: { language: new URLSearchParams(location.search).get('lang') ?? 'en', theme: new URLSearchParams(location.search).get('theme') ?? 'system', kamalImage: 'ghcr.io/basecamp/kamal:v2.12.0', dataDir: '~/Library/Application Support/Hantra', onboarded: !fresh },
  vault: { initialized: !fresh, mode: 'keychain', locked: false, autoLockMinutes: 15, itemCount: 7, keychainError: false },
  kamalReady: !fresh,
  servers: [
    { id: 's1', name: 'Production', host: '203.0.113.24', port: 22, user: 'root', authType: 'generated', publicKey: 'ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIM2v8Q0p4m4Jx3Kq7W9dYQn1Zr5c hantra@macbook', hostFingerprint: 'SHA256:3f6r9QmVd1kT0xPa7yLw2bZ8cH4nE5uJ6sGqR1oMiXk', keyInstalled: true, os: 'Ubuntu 24.04.3 LTS', arch: 'amd64', ramMb: 3911, diskFreeMb: 51234, diskTotalMb: 78012, dockerInstalled: true, dockerVersion: '28.5.1', lastCheckedAt: now - 42 * min, createdAt: now - 30 * 86400_000 },
    { id: 's2', name: 'Staging', host: '198.51.100.7', port: 2222, user: 'deploy', authType: 'imported', publicKey: 'ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIK1t6pX0Lq hantra@macbook', hostFingerprint: 'SHA256:Zq1W8eP3vN7mK2cR5tY9uI0oL4aS6dF8gH1jB3nM5xQ', keyInstalled: true, os: 'Debian 13', arch: 'arm64', ramMb: 1963, diskFreeMb: 1480, diskTotalMb: 24576, dockerInstalled: true, dockerVersion: '28.4.0', lastCheckedAt: now - 3 * 86400_000, createdAt: now - 12 * 86400_000 },
  ] as any[],
  projects: [] as any[],
  runs: [] as any[],
  logs: {} as Record<string, string[]>,
  git: [
    { id: 'g1', name: 'Personal GitHub', provider: 'github', kind: 'token', host: 'github.com', username: 'x-access-token', publicKey: '', caCert: '', createdAt: now - 20 * 86400_000 },
    { id: 'g2', name: 'Company GitLab', provider: 'gitlab', kind: 'token', host: 'git.company.com', username: 'oauth2', publicKey: '', caCert: '-----BEGIN CERTIFICATE-----', createdAt: now - 6 * 86400_000 },
  ] as any[],
  env: {
    t1: {
      clear: [{ key: 'NODE_ENV', value: 'production' }, { key: 'NEXT_PUBLIC_SITE_URL', value: 'https://shop.example.com' }],
      secrets: [
        { id: 'v1', key: 'DATABASE_URL', hint: 'ab12', updatedAt: now - 5 * 86400_000 },
        { id: 'v2', key: 'MIDTRANS_SERVER_KEY', hint: '9f0c', updatedAt: now - 2 * 86400_000 },
        { id: 'v3', key: 'SESSION_SECRET', hint: 'x7Qe', updatedAt: now - 9 * 86400_000 },
      ],
    },
  } as Record<string, any>,
}

function target(tid: string, serverId: string, serviceName: string, domain: string, version: string, setupDone = true) {
  return { id: tid, projectId: '', serverId, serviceName, domain, ssl: true, envClear: {}, secretKeys: [], setupDone, currentVersion: version, createdAt: now - 20 * 86400_000 }
}

function addRun(r: any) {
  db.runs.unshift(r)
  db.logs[r.id] = sampleLog(r.version, r.status === 'failed')
}

function sampleLog(version: string, failed = false) {
  const lines = [
    `INFO [a1b2c3d4] Running docker buildx build --platform linux/amd64 --builder kamal-local-docker-container -t localhost:5555/coffee-shop:${version} --label service="coffee-shop" --file Dockerfile.hantra . as dev@localhost`,
    '#1 [internal] load build definition from Dockerfile.hantra',
    '#5 [deps 2/4] COPY package.json package-lock.json ./',
    '#6 [deps 3/4] RUN npm ci',
    '#6 41.2 added 412 packages in 39s',
    '#9 [build 4/5] RUN npm run build',
    '#9 12.8 ✓ Compiled successfully',
    '#12 exporting to image',
    `INFO [e5f6a7b8] Running docker push localhost:5555/coffee-shop:${version} as dev@localhost`,
    `INFO [c9d0e1f2] Running docker pull localhost:5555/coffee-shop:${version} on 203.0.113.24`,
    'INFO [f3a4b5c6] Running docker run --detach --restart unless-stopped --name coffee-shop-web-' + version + ' ... on 203.0.113.24',
    'INFO [d7e8f9a0] Running docker exec kamal-proxy kamal-proxy deploy coffee-shop-web --target "a1b2c3:3000" --host "shop.example.com" --health-check-path "/" on 203.0.113.24',
  ]
  if (failed) {
    lines.push('ERROR (SSHKit::Command::Failed): Exception while executing on host 203.0.113.24: docker exit status: 1')
    lines.push('docker stderr: Error: target failed to become healthy within configured timeout (30s)')
  } else {
    lines.push('INFO Container is healthy!', `Finished all in 74.3 seconds`)
  }
  return lines
}

if (!fresh) {
  const p1 = { id: 'p1', name: 'Coffee Shop', sourceType: 'local', localPath: '~/projects/coffee-shop', gitUrl: '', gitBranch: '', gitCredRef: '', framework: 'nextjs', packageManager: 'pnpm', appPort: 3000, healthcheckPath: '/', dockerfileMode: 'generated', createdAt: now - 20 * 86400_000, target: target('t1', 's1', 'coffee-shop', 'shop.example.com', '8c1f2ab'), serverName: 'Production', serverHost: '203.0.113.24', lastRun: null, url: 'https://shop.example.com', dir: '~/projects/coffee-shop', folderOk: true }
  const p2 = { id: 'p2', name: 'Docs', sourceType: 'git', localPath: '', gitUrl: 'https://github.com/acme/docs.git', gitBranch: 'main', gitCredRef: 'g1', framework: 'vite', packageManager: 'npm', appPort: 8080, healthcheckPath: '/', dockerfileMode: 'generated', createdAt: now - 9 * 86400_000, target: target('t2', 's1', 'docs', 'docs.example.com', '41d9e07'), serverName: 'Production', serverHost: '203.0.113.24', lastRun: null, url: 'https://docs.example.com', dir: '', folderOk: true }
  const p4 = { id: 'p4', name: 'Automations', sourceType: 'image', localPath: '', image: 'n8nio/n8n:1.80.0', gitUrl: '', gitBranch: '', gitCredRef: '', framework: 'image', packageManager: '', appPort: 5678, healthcheckPath: '/healthz', dockerfileMode: 'generated', createdAt: now - 1 * 86400_000, target: target('t4', 's2', 'automations', 'flows.example.com', '20261201090000'), serverName: 'Staging', serverHost: '198.51.100.7', lastRun: null, url: 'https://flows.example.com', dir: '', folderOk: true }
  const p3 = { id: 'p3', name: 'Checkout API', sourceType: 'local', localPath: '~/projects/checkout-api', gitUrl: '', gitBranch: '', gitCredRef: '', framework: 'node', packageManager: 'bun', appPort: 4000, healthcheckPath: '/health', dockerfileMode: 'generated', createdAt: now - 3 * 86400_000, target: target('t3', 's2', 'checkout-api', '', '', false), serverName: 'Staging', serverHost: '198.51.100.7', lastRun: null, url: '', dir: '~/projects/checkout-api', folderOk: true }
  for (const p of [p1, p2, p3, p4]) p.target.projectId = p.id
  db.projects.push(p4, p3, p2, p1)

  const mk = (o: any) => ({ commitInfo: '', errorCode: '', errorParams: {}, stage: 'done', serverName: 'Production', ...o })
  addRun(mk({ id: 'r1', targetId: 't1', projectId: 'p1', projectName: 'Coffee Shop', kind: 'setup', version: 'f02a9c1', status: 'success', stages: stagesDone(now - 9 * 86400_000), startedAt: now - 9 * 86400_000, finishedAt: now - 9 * 86400_000 + 312_000 }))
  addRun(mk({ id: 'r2', targetId: 't2', projectId: 'p2', projectName: 'Docs', kind: 'setup', version: '41d9e07', status: 'success', commitInfo: 'Update install guide', stages: stagesDone(now - 6 * 86400_000), startedAt: now - 6 * 86400_000, finishedAt: now - 6 * 86400_000 + 98_000 }))
  addRun(mk({ id: 'r3', targetId: 't1', projectId: 'p1', projectName: 'Coffee Shop', kind: 'deploy', version: '5b77e3d', status: 'failed', errorCode: 'HEALTHCHECK_FAILED', errorParams: { port: '3000', path: '/' }, stage: 'health', commitInfo: 'Add checkout page', stages: stagesDone(now - 2 * 86400_000).map((s, i) => (i === 4 ? { ...s, status: 'failed' } : i > 4 ? { ...s, status: 'pending' } : s)), startedAt: now - 2 * 86400_000, finishedAt: now - 2 * 86400_000 + 141_000 }))
  addRun(mk({ id: 'r4', targetId: 't1', projectId: 'p1', projectName: 'Coffee Shop', kind: 'deploy', version: '8c1f2ab', status: 'success', commitInfo: 'Fix checkout health route', stages: stagesDone(now - 47 * min), startedAt: now - 47 * min, finishedAt: now - 47 * min + 74_000 }))
  p1.lastRun = db.runs[0]
  p2.lastRun = db.runs.find((r) => r.id === 'r2')
}

function projectView(p: any) {
  return { ...p, lastRun: db.runs.find((r) => r.projectId === p.id) ?? null }
}

function serverView(s: any) {
  return { ...s, appCount: db.projects.filter((p) => p.target?.serverId === s.id).length }
}

function vaultEntries() {
  const out: any[] = []
  for (const p of db.projects) {
    const env = db.env[p.target?.id]
    for (const s of env?.secrets ?? []) out.push({ id: s.id, kind: 'env_secret', scope: `target:${p.target.id}`, name: s.key, hint: s.hint, createdAt: s.updatedAt, updatedAt: s.updatedAt, revealedAt: 0, group: 'project', ownerId: p.id, ownerName: p.name })
  }
  for (const s of db.servers) out.push({ id: 'k' + s.id, kind: 'ssh_key', scope: `server:${s.id}`, name: 'access_key', hint: '', createdAt: s.createdAt, updatedAt: s.createdAt, revealedAt: 0, group: 'server', ownerId: s.id, ownerName: s.name })
  for (const g of db.git) out.push({ id: 'k' + g.id, kind: g.kind === 'token' ? 'git_token' : 'git_ssh_key', scope: `git:${g.id}`, name: g.kind, hint: g.kind === 'token' ? 'Fq2z' : '', createdAt: g.createdAt, updatedAt: g.createdAt, revealedAt: 0, group: 'git', ownerId: g.id, ownerName: g.name })
  return out
}

let mockFixed = false
// ?update shows a new version waiting.
const upd = {
  current: '0.1.0', latest: new URLSearchParams(location.search).has('update') ? '0.2.0' : '0.1.0', checkedAt: Date.now(),
  url: 'https://github.com/Naqara-Dev/Hantra/releases/tag/v0.2.0', auto: true, skipped: '', canApply: true, command: '', errorCode: '',
  notes: '### Adding a project\n- Type the project folder\'s path with completion, or pick one of the recent projects Hantra finds on your computer.\n- Already using Kamal? The env vars, secrets, app name and server from your **config/deploy.yml** come along.\n\n### Env and secrets\n- The `.env` files in the project folder can be imported with one click.\n- A new readiness check lists the secrets that still have no value.',
}
const updStatus = () => ({ ...upd, available: upd.latest !== upd.current })
const mcp = { level: new URLSearchParams(location.search).has('mcp') ? 'deploy' : 'off', confirm: true }
// ?mcp also simulates an assistant asking to deploy a few seconds after load.
if (new URLSearchParams(location.search).has('mcp')) {
  setTimeout(() => Events.Emit('mcp:approval', { id: 'a1', client: 'Claude Code', action: 'deploy', project: 'Coffee Shop', detail: '' }), 2500)
}
const trustedGit = new Set(['github.com', 'gitlab.com', 'bitbucket.org'])

function invalid(field: string, reason: string, extra: Record<string, string> = {}) {
  return appError('INVALID_INPUT', { field, reason, ...extra })
}

function normHost(h: string) {
  return h.trim().toLowerCase().replace(/:443$/, '')
}

function checkGitCommon(inp: any) {
  if (!inp.name?.trim()) throw invalid('name', 'required')
  if (db.git.some((g) => g.name.toLowerCase() === inp.name.trim().toLowerCase())) throw invalid('name', 'duplicate')
  if (!inp.host?.trim()) throw invalid('host', 'required')
  if (inp.host.includes('://')) throw invalid('host', 'format')
  if (!/^[a-z0-9.-]+(:\d+)?$/i.test(inp.host.trim())) throw invalid('host', 'format')
}

function appError(code: string, params: Record<string, string> = {}, detail = '') {
  const e = new Error(code) as Error & { cause: unknown }
  e.cause = { code, params, detail }
  return e
}

async function simulate(run: any, fail: boolean) {
  const lines = sampleLog(run.version, fail)
  const per = Math.ceil(lines.length / 5)
  for (let i = 0; i < STAGES.length - 1; i++) {
    const stage = STAGES[i]
    run.stage = stage
    const prev = run.stages ?? []
    run.stages = STAGES.map((key, j) => ({
      key,
      status: j < i ? 'done' : j === i ? 'running' : 'pending',
      startedAt: j < i ? prev[j].startedAt : j === i ? Date.now() : 0,
      finishedAt: j < i ? prev[j].finishedAt || Date.now() : 0,
    }))
    Events.Emit('deploy:stage', { runId: run.id, stage, stages: run.stages })
    const chunk = lines.slice(i * per, (i + 1) * per)
    db.logs[run.id].push(...chunk)
    Events.Emit('deploy:log', { runId: run.id, lines: chunk })
    await wait(1400)
    if (fail && stage === 'health') break
  }
  run.finishedAt = Date.now()
  if (fail) {
    run.status = 'failed'
    run.errorCode = 'HEALTHCHECK_FAILED'
    run.errorParams = { port: '3000', path: '/' }
    run.stages = run.stages.map((s: any) => (s.status === 'running' ? { ...s, status: 'failed' } : s))
  } else {
    run.status = 'success'
    run.stage = 'done'
    const t0 = Date.now()
    run.stages = run.stages.map((s: any) => ({ ...s, status: 'done', startedAt: s.startedAt || t0, finishedAt: s.finishedAt || t0 }))
    const p = db.projects.find((x) => x.target?.id === run.targetId)
    if (p) {
      p.target.currentVersion = run.version
      p.target.setupDone = true
    }
  }
  Events.Emit('deploy:stage', { runId: run.id, stage: run.stage, stages: run.stages })
  const p = db.projects.find((x) => x.target?.id === run.targetId)
  Events.Emit('deploy:finished', { runId: run.id, targetId: run.targetId, projectId: run.projectId, kind: run.kind, status: run.status, version: run.version, errorCode: run.errorCode, errorParams: run.errorParams, url: p?.url ?? '' })
}

function startRun(targetId: string, kind: string, version?: string) {
  const p = db.projects.find((x) => x.target?.id === targetId)
  if (!p) throw appError('NOT_FOUND')
  if (db.runs.some((r) => r.targetId === targetId && r.status === 'running')) throw appError('BUSY')
  const s = db.servers.find((x) => x.id === p.target.serverId)
  const run = { id: id(), targetId, projectId: p.id, projectName: p.name, serverName: s?.name ?? '', kind, version: version ?? Math.random().toString(16).slice(2, 9), commitInfo: kind === 'deploy' ? 'Work in progress' : '', status: 'running', stage: 'prepare', errorCode: '', errorParams: {}, stages: [], startedAt: Date.now(), finishedAt: 0 }
  db.runs.unshift(run)
  db.logs[run.id] = []
  // Add ?fail to the URL to review the error path.
  simulate(run, new URLSearchParams(location.search).has('fail'))
  return run.id
}

const portal = {
  enabled: new URLSearchParams(location.search).has('portalon'),
  reach: 'network', port: 7420, hosts: '', hasPassword: new URLSearchParams(location.search).has('portalon'),
  sessions: [
    { id: 'a1b2c3d4', ip: '192.168.1.23', agent: 'Safari · iPhone', created: now - 3 * 3600_000, seen: now - 2 * min },
    { id: 'e5f6a7b8', ip: '100.101.7.12', agent: 'Chrome · Windows', created: now - 26 * 3600_000, seen: now - 50 * min },
  ] as any[],
}
function portalStatus() {
  const on = portal.enabled
  const scheme = portal.reach === 'network' ? 'https' : 'http'
  const urls = !on ? [] : portal.reach === 'network'
    ? [`${scheme}://192.168.1.5:${portal.port}`, `${scheme}://100.88.12.4:${portal.port}`]
    : [`http://localhost:${portal.port}`]
  return { ...portal, running: on, urls, error: '', headless: false, sessions: on ? portal.sessions : [],
    fingerprint: on && portal.reach === 'network' ? '3F:A9:12:C4:7E:0B:55:D1:9A:6C:E2:48:B3:10:7F:C9:24:8D:EE:61:05:9B:3A:C7:70:12:4F:D8:B6:2E:91:AC' : '' }
}

const handlers: Record<string, (...a: any[]) => unknown> = {
  'System.AppVersion': () => '0.1.0-dev',
  'System.Settings': () => ({ ...db.settings }),
  'System.MCPStatus': () => ({ level: mcp.level, confirm: mcp.confirm, listening: mcp.level !== 'off', command: '/Applications/Hantra.app/Contents/MacOS/hantra' }),
  'System.PortalStatus': () => portalStatus(),
  'System.SetPortal': (inp: any) => {
    if (inp.port < 1024 || inp.port > 65535) throw invalid('port', 'range', { min: '1024', max: '65535' })
    if (inp.enabled && !portal.hasPassword) throw appError('PORTAL_NO_PASSWORD', {})
    if (inp.enabled && inp.port === 8080) throw appError('PORTAL_PORT_BUSY', { port: '8080' })
    Object.assign(portal, { enabled: inp.enabled, reach: inp.reach, port: inp.port, hosts: inp.hosts })
    return portalStatus()
  },
  'System.SetPortalPassword': (pw: string) => {
    if ([...pw].length < 10) throw invalid('password', 'tooShort', { min: '10' })
    portal.hasPassword = true
    portal.sessions = []
  },
  'System.PortalSignOutAll': () => void (portal.sessions = []),
  'System.AnswerMCP': (_id: string, allow: boolean) => {
    if (allow) setTimeout(() => Events.Emit('mcp:started', { runId: db.runs[0]?.id ?? '', client: 'Claude Code', action: 'deploy', project: 'Coffee Shop' }), 300)
  },
  'System.UpdateStatus': () => updStatus(),
  'System.CheckUpdate': async () => { await wait(700); upd.checkedAt = Date.now(); return updStatus() },
  'System.ApplyUpdate': async () => {
    for (let d = 0; d <= 40; d += 4) {
      Events.Emit('update:progress', { phase: 'download', done: d * 1e6, total: 40e6 })
      await wait(150)
    }
    Events.Emit('update:progress', { phase: 'install', done: 0, total: 0 })
    await wait(800)
    throw appError('UPDATE_NO_PERMISSION', { path: '/Applications' })
  },
  'System.SetSetting': (k: string, v: string) => {
    if (k === 'update_skip') return void (upd.skipped = v)
    if (k === 'update_check') return void (upd.auto = v === '1')
    if (k === 'mcp_level') return void (mcp.level = v)
    if (k === 'mcp_confirm') return void (mcp.confirm = v === '1')
    if (k === 'onboarded') db.settings.onboarded = v === '1'
    else (db.settings as any)[k] = v
  },
  'System.Status': () => ({
    docker: { installed: true, running: !dockerDown, clientVersion: '28.5.1', serverVersion: '28.5.1', platform: 'OrbStack', context: 'orbstack', arch: 'arm64' },
    kamalImage: db.settings.kamalImage,
    kamalReady: db.kamalReady,
    vault: { ...db.vault, itemCount: vaultEntries().length },
  }),
  'System.OpenDocker': async () => {
    await wait(1500)
    mockFixed = true
    setTimeout(() => (dockerDown = false), 2500)
  },
  'System.PullKamal': async () => {
    for (let i = 0; i <= 12; i++) {
      Events.Emit('kamal:pull', { image: db.settings.kamalImage, layers: 12, done: i, fraction: i / 12, line: '', finished: i === 12 })
      await wait(250)
    }
    db.kamalReady = true
  },
  'System.CancelPull': () => {},
  'System.PickFolder': () => '~/projects/coffee-shop',
  'System.SuggestFolders': () => [
    { path: '/Users/you/projects/coffee-shop', display: '~/projects/coffee-shop', name: 'coffee-shop', kind: 'git' },
    { path: '/Users/you/projects/rails/kamal-shop', display: '~/projects/rails/kamal-shop', name: 'kamal-shop', kind: 'git' },
    { path: '/Users/you/code/blog-api', display: '~/code/blog-api', name: 'blog-api', kind: 'project' },
    { path: '/Users/you/Desktop/landing', display: '~/Desktop/landing', name: 'landing', kind: 'project' },
  ],
  'System.CompleteFolder': (input: string) => {
    const tree: Record<string, [string, string][]> = {
      '~/': [['Desktop', ''], ['Documents', ''], ['Downloads', ''], ['code', ''], ['projects', '']],
      '~/projects/': [['coffee-shop', 'git'], ['go', ''], ['rails', ''], ['notes', '']],
      '~/projects/rails/': [['kamal-shop', 'git'], ['admin', 'git']],
      '~/code/': [['blog-api', 'project']],
    }
    const v = input.startsWith('~') ? input : '~/' + input
    const cut = v.lastIndexOf('/') + 1
    const dir = v.slice(0, cut), pre = v.slice(cut).toLowerCase()
    return (tree[dir] ?? []).filter(([n]) => n.toLowerCase().startsWith(pre))
      .map(([name, kind]) => ({ path: '/Users/you/' + dir.slice(2) + name, display: dir + name, name, kind }))
  },
  'System.PickFile': () => '/Users/you/Downloads/vps.pem',
  'System.LocalKeys': () => [
    { path: '/Users/you/.ssh/id_ed25519', name: 'id_ed25519', type: 'ED25519', encrypted: false },
    { path: '/Users/you/.ssh/id_rsa', name: 'id_rsa', type: 'RSA 4096', encrypted: true },
    { path: '/Users/you/.ssh/hetzner', name: 'hetzner', type: 'ED25519', encrypted: false },
  ],

  'Vault.Status': () => ({ ...db.vault, itemCount: vaultEntries().length }),
  'Vault.Setup': (mode: string) => Object.assign(db.vault, { initialized: true, mode, locked: false }),
  'Vault.Unlock': (pass: string) => {
    if (pass !== 'passphrase') throw appError('VAULT_BAD_PASSPHRASE')
    db.vault.locked = false
  },
  'Vault.Lock': () => {
    if (db.vault.mode === 'passphrase') db.vault.locked = true
    Events.Emit('vault:locked')
  },
  'Vault.SetPassphrase': () => Object.assign(db.vault, { mode: 'passphrase' }),
  'Vault.UseKeychain': () => Object.assign(db.vault, { mode: 'keychain', locked: false }),
  'Vault.SetAutoLock': (m: number) => (db.vault.autoLockMinutes = m),
  'Vault.Entries': () => vaultEntries(),
  'Vault.Reveal': () => 'postgres://app:s3cr3t@10.0.0.4:5432/app',

  'Servers.List': () => db.servers.map(serverView),
  'Servers.Get': (sid: string) => db.servers.find((s) => s.id === sid) ?? null,
  'Servers.Apps': (sid: string) => db.projects.filter((p) => p.target?.serverId === sid).map((p) => ({ targetId: p.target.id, projectId: p.id, projectName: p.name, domain: p.target.domain, version: p.target.currentVersion })),
  'Servers.Workloads': async (sid: string) => {
    await wait(700)
    if (sid !== 's1') return []
    return [
      { kind: 'compose', name: 'shop', detail: '/home/ubuntu/shop', running: 3, total: 4, ports: ['4000', '4001'], domains: [] },
      { kind: 'container', name: 'metabase', detail: 'metabase:v0.52.4', running: 0, total: 1, ports: [], domains: [] },
      { kind: 'web', name: 'nginx', detail: '', running: 1, total: 1, ports: [], domains: ['shop.example.com', 'www.shop.example.com'] },
    ]
  },
  'Servers.SetProxyPort': async (sid: string, port: number) => {
    await wait(600)
    const srv = db.servers.find((x) => x.id === sid) as any
    if (new URLSearchParams(location.search).has('proxylocked')) throw appError('PROXY_MODE_LOCKED')
    if (port === 8080 && new URLSearchParams(location.search).has('porttaken')) throw appError('PROXY_PORT_TAKEN', { port: '8080', free: '8082' })
    srv.proxyPort = port
    return { ...srv }
  },
  'Servers.WebServerBlock': (tid: string, owner: string) => {
    const p = db.projects.find((x) => x.target?.id === tid)
    const srv = db.servers.find((x) => x.id === p?.target?.serverId) as any
    if (!srv?.proxyPort || !p?.target?.domain) return { owner: '', config: '' }
    const d = p.target.domain, up = `127.0.0.1:${srv.proxyPort}`
    const cloudflare = true
    if (owner === 'caddy') return { owner, cloudflare, apply: 'sudo caddy validate --config /etc/caddy/Caddyfile && sudo systemctl reload caddy', config: `# Cloudflare: set SSL/TLS to Full (strict). Caddy sends HTTP to\n# HTTPS itself, so Flexible would redirect in a loop.\n${d} {\n\treverse_proxy ${up}\n}\n` }
    if (owner === 'apache2') return { owner, cloudflare, apply: 'sudo apachectl configtest && sudo systemctl reload apache2', config: `<VirtualHost *:80>\n    ServerName ${d}\n    ProxyPreserveHost On\n    ProxyPass / http://${up}/ upgrade=websocket\n    ProxyPassReverse / http://${up}/\n</VirtualHost>\n` }
    return { owner: 'nginx', cloudflare, apply: 'sudo nginx -t && sudo systemctl reload nginx', config: `server {\n    listen 80;\n    listen [::]:80;\n    server_name ${d};\n    # For HTTPS, copy the listen 443 and ssl_certificate lines\n    # from one of your other sites.\n\n    location / {\n        proxy_pass http://${up};\n        proxy_http_version 1.1;\n        proxy_set_header Host $host;\n        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;\n        proxy_set_header X-Forwarded-Proto $scheme;\n        proxy_set_header Upgrade $http_upgrade;\n        proxy_set_header Connection "upgrade";\n    }\n}\n` }
  },
  'Projects.CheckSite': async (tid: string) => {
    await wait(1400)
    const p = db.projects.find((x) => x.target?.id === tid)
    const u = p?.url ?? ''
    const domain = p?.target?.domain ?? ''
    if (new URLSearchParams(location.search).has('siteloop')) return { url: u, ok: false, note: 'cfFlexible', params: { url: u, domain, status: '301' } }
    return { url: u, ok: true, note: '', params: { url: u, domain, status: '200' } }
  },
  'Servers.ScanHostKey': async () => {
    await wait(600)
    return { key: 'ssh-ed25519 AAAA', fingerprint: 'SHA256:7nQe2Lr0yX4pV9cB1mK6sT3wJ8hF5dA2zG0uI7oN4qE', algorithm: 'ssh-ed25519', software: 'OpenSSH_9.6p1 Ubuntu-3ubuntu13.18', latencyMs: 24 }
  },
  'Servers.Create': async (inp: any) => {
    await wait(500)
    const s = { id: id(), name: inp.name || inp.host, host: inp.host, port: inp.port, user: inp.user, authType: inp.authMethod, publicKey: 'ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAINew hantra@macbook', hostFingerprint: 'SHA256:7nQe2Lr0yX4pV9cB1mK6sT3wJ8hF5dA2zG0uI7oN4qE', keyInstalled: false, os: '', arch: '', ramMb: 0, diskFreeMb: 0, diskTotalMb: 0, dockerInstalled: false, dockerVersion: '', lastCheckedAt: 0, createdAt: Date.now() }
    db.servers.push(s)
    return s
  },
  'Servers.InstallCommand': () => "mkdir -p ~/.ssh && chmod 700 ~/.ssh && echo 'ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAINew hantra@macbook' >> ~/.ssh/authorized_keys && chmod 600 ~/.ssh/authorized_keys",
  'Servers.InstallKey': async (sid: string, pw: string) => {
    await wait(900)
    if (pw === 'wrong') throw appError('SSH_AUTH_FAILED')
    const s = db.servers.find((x) => x.id === sid)
    Object.assign(s, { keyInstalled: true, os: 'Ubuntu 24.04.3 LTS', arch: 'amd64', ramMb: 3911, diskFreeMb: 70100, diskTotalMb: 78012, lastCheckedAt: Date.now() })
    return s
  },
  'Servers.Test': async (sid: string) => {
    await wait(700)
    const s = db.servers.find((x) => x.id === sid)
    s.lastCheckedAt = Date.now()
    return s
  },
  'Servers.TrustHostKey': (sid: string) => db.servers.find((x) => x.id === sid),
  'Servers.Update': (sid: string, up: any) => Object.assign(db.servers.find((x) => x.id === sid), up),
  'Servers.Delete': (sid: string) => {
    db.servers = db.servers.filter((s) => s.id !== sid)
  },

  'Projects.List': () => db.projects.map(projectView),
  'Projects.Get': (pid: string) => {
    const p = db.projects.find((x) => x.id === pid)
    return p ? projectView(p) : null
  },
  'Projects.InspectFolder': async (path: string) => {
    await wait(400)
    if (!path?.trim()) throw invalid('localPath', 'required')
    if (!path.startsWith('/') && !path.startsWith('~')) throw invalid('localPath', 'format')
    const py = /py|django|api/i.test(path)
    const detect = py
      ? { framework: 'django', stack: 'django', language: 'python', packageManager: '', appPort: 8000, hasDockerfile: false, nextStandalone: false, hasBuildScript: false, outputDir: '', name: 'blog', isGitRepo: true, healthPath: '', notes: [] }
      : { framework: 'sveltekit', stack: 'sveltekit', language: 'node', packageManager: 'pnpm', appPort: 3000, hasDockerfile: false, nextStandalone: false, hasBuildScript: true, outputDir: '', name: 'coffee-shop', isGitRepo: true, healthPath: '', notes: ['needsAdapterNode'] }
    const existing = /kamal|shop/i.test(path)
      ? { service: 'shop', domain: 'shop.example.com', ssl: true, appPort: 3000, healthPath: '/up', envClear: { RAILS_ENV: 'production', WEB_CONCURRENCY: '2' },
          secretKeys: ['RAILS_MASTER_KEY', 'DATABASE_URL', 'STRIPE_KEY'], found: ['RAILS_MASTER_KEY', 'DATABASE_URL'], hosts: ['203.0.113.10'], dockerfile: '' }
      : null
    return { pendingId: '', detect, version: { version: '8c1f2ab', dirty: true, commit: '8c1f2ab', message: 'Fix checkout health route' }, branches: [], existing }
  },
  'Projects.InspectGit': async (url: string, _branch: string, credID: string) => {
    url = url ?? ''
    if (!url.trim()) throw invalid('gitUrl', 'required')
    if (/^https?:\/\/[^/@]+@/.test(url)) throw invalid('gitUrl', 'credentialsInUrl')
    const ssh = /^(ssh:\/\/)?[^@/]+@([^:/]+)[:/]/.exec(url)
    if (ssh && !trustedGit.has(ssh[2])) throw appError('HOST_KEY_UNKNOWN', { host: ssh[2], fingerprint: 'SHA256:p0Qx3mT8vK1cN6zR4yW2aL9eH5uJ7sD3fG1bV8nM2kE', key: 'ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIGitHostExample', git: '1' })
    const cred = db.git.find((g) => g.id === credID)
    if (cred && ssh && cred.kind === 'token') throw invalid('gitCredRef', 'credKind')
    if (/notfound/.test(url)) throw appError('GIT_REPO_NOT_FOUND', { host: new URL(url.startsWith('http') ? url : 'https://x').host })
    await wait(1200)
    return { pendingId: 'pend1', detect: { framework: 'dockerfile', stack: 'go', language: 'go', packageManager: '', appPort: 8080, hasDockerfile: true, name: 'docs', healthPath: '', notes: [] }, version: { version: '41d9e07' }, branches: ['main', 'develop'], existing: null }
  },
  'Projects.GitBranches': async () => ['main', 'develop', 'release/1.2'],
  'Projects.Create': (inp: any) => {
    const pid = id()
    const tid = id()
    const s = db.servers.find((x) => x.id === inp.serverId)
    if (inp.sourceType === 'image') {
      const issue = validateImage(inp.image ?? '')
      if (issue) throw invalid('image', issue.reason, issue.params ?? {})
      Object.assign(inp, { framework: 'image', packageManager: '', dockerfileMode: 'generated' })
    }
    const p = { ...inp, id: pid, createdAt: Date.now(), target: inp.serverId ? { ...target(tid, inp.serverId, inp.name.toLowerCase().replace(/[^a-z0-9]+/g, '-'), inp.domain, '', false), projectId: pid } : null, serverName: s?.name ?? '', serverHost: s?.host ?? '', lastRun: null, url: inp.domain ? `https://${inp.domain}` : s ? `http://${s.host}` : '', dir: inp.localPath, folderOk: true }
    db.projects.unshift(p)
    return projectView(p)
  },
  'Projects.Update': (pid: string, up: any) => {
    const p = db.projects.find((x) => x.id === pid)
    Object.assign(p, up)
    if (p.target) Object.assign(p.target, { serverId: up.serverId, serviceName: up.serviceName, domain: up.domain, ssl: up.ssl })
    return projectView(p)
  },
  'Projects.Delete': (pid: string) => {
    db.projects = db.projects.filter((p) => p.id !== pid)
  },
  'Projects.Env': (tid: string) => db.env[tid] ?? { clear: [], secrets: [] },
  'Projects.SaveEnv': (tid: string, inp: any) => {
    const old = db.env[tid]?.secrets ?? []
    db.env[tid] = {
      clear: inp.clear,
      secrets: inp.secrets.map((s: any) => (s.keep ? old.find((o: any) => o.key === s.key) : { id: id(), key: s.key, hint: s.value.slice(-4), updatedAt: Date.now() })),
    }
    return db.env[tid]
  },
  'Projects.RevealSecret': () => 'example-secret-value-9f0c',
  'Projects.EnvFiles': () => [
    { name: '.env.production', path: '/Users/you/projects/coffee-shop/.env.production', keys: 6 },
    { name: '.env', path: '/Users/you/projects/coffee-shop/.env', keys: 9 },
    { name: '.env.example', path: '/Users/you/projects/coffee-shop/.env.example', keys: 9 },
  ],
  'Projects.ParseDotenv': () => [
    { key: 'NODE_ENV', value: 'production', isSecret: false },
    { key: 'REDIS_URL', value: 'redis://10.0.0.5:6379', isSecret: true },
  ],
  'Projects.ParseDotenvText': (text: string) =>
    text.split('\n').map((l) => l.trim()).filter((l) => l && !l.startsWith('#') && l.includes('=')).map((l) => {
      const key = l.slice(0, l.indexOf('=')).replace(/^export\s+/, '').trim()
      return { key, value: l.slice(l.indexOf('=') + 1).trim(), isSecret: /SECRET|TOKEN|PASSWORD|KEY|DATABASE_URL/.test(key) }
    }),
  'Projects.PreviewConfig': () => ({}),
  'Projects.GitCredentials': () => db.git,
  'Projects.CreateGitToken': (inp: any) => {
    checkGitCommon(inp)
    if (!inp.token) throw invalid('token', 'required')
    if (inp.token.length < 8) throw invalid('token', 'tooShort', { min: '8' })
    if (/\s/.test(inp.token)) throw invalid('token', 'whitespace')
    if (inp.caCert && !inp.caCert.includes('BEGIN CERTIFICATE')) throw invalid('caCert', 'format')
    const g = { id: id(), name: inp.name.trim(), provider: inp.provider, kind: 'token', host: normHost(inp.host), username: inp.username, publicKey: '', caCert: inp.caCert, createdAt: Date.now() }
    db.git.push(g)
    return g
  },
  'Projects.CreateGitKey': (inp: any) => {
    checkGitCommon(inp)
    const g = { id: id(), name: inp.name.trim(), provider: inp.provider, kind: 'ssh_key', host: normHost(inp.host), username: 'git', publicKey: inp.keyPath ? '' : 'ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIDeployKeyExample hantra-deploy', caCert: '', createdAt: Date.now() }
    db.git.push(g)
    return g
  },
  'Projects.ScanGitHost': async () => {
    await wait(300)
    return { host: 'git.company.com', key: 'ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIGitHostExample', fingerprint: 'SHA256:p0Qx3mT8vK1cN6zR4yW2aL9eH5uJ7sD3fG1bV8nM2kE' }
  },
  'Projects.TrustGitHost': (host: string) => {
    trustedGit.add(host)
  },
  'Projects.Icon': (pid: string) =>
    pid === 'p1' ? 'data:image/svg+xml;base64,' + btoa('<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 32 32"><circle cx="16" cy="16" r="14" fill="#6b3f1d"/><path d="M11 9c6 3 4 11 10 14" stroke="#e9c79a" stroke-width="2.4" fill="none" stroke-linecap="round"/></svg>') : '',
  'Projects.DeleteGitCredential': (gid: string) => {
    db.git = db.git.filter((g) => g.id !== gid)
  },

  'Deploys.Readiness': async (tid: string) => {
    await wait(900)
    const p = db.projects.find((x) => x.target?.id === tid)
    const bad = new URLSearchParams(location.search).has('notready') && !mockFixed
    const ok = (key: string, params: any = {}, note = '') => ({ key, state: 'ok', code: '', note, fix: '', params })
    const checks = [
      bad ? { key: 'laptopDocker', state: 'fail', code: 'DOCKER_NOT_RUNNING', note: '', fix: 'openDocker', params: {} } : ok('laptopDocker', { version: '28.5.1' }),
      bad ? { key: 'kamalImage', state: 'skip', code: '', note: '', fix: '', params: {} } : ok('kamalImage', { image: db.settings.kamalImage }),
      ok('vault'),
      ok('source', { path: p?.localPath ?? '', image: p?.image ?? '' }, p?.sourceType ?? 'local'),
      ok('files'),
      ok('server', { server: p?.serverName ?? '', host: p?.serverHost ?? '' }),
      bad ? { key: 'serverDocker', state: 'fail', code: 'REMOTE_DOCKER_DENIED', note: 'noGroup', fix: '', params: { user: 'deploy' } } : ok('serverDocker', { version: '28.5.1' }),
      p?.target?.setupDone ? { key: 'service', state: 'skip', code: '', note: '', fix: '', params: {} }
        : bad ? { key: 'service', state: 'warn', code: 'SERVICE_TAKEN', note: '', fix: '', params: { service: p?.target?.serviceName ?? 'app' } }
        : ok('service', { service: p?.target?.serviceName ?? 'app' }),
      (() => {
        const srv = db.servers.find((x) => x.id === p?.target?.serverId) as any
        if (srv?.proxyPort) return ok('ports', { port: String(srv.proxyPort), owner: 'nginx' }, 'shared')
        return bad ? { key: 'ports', state: 'fail', code: 'PORT_IN_USE', note: 'webSites', fix: 'shareProxy', params: { port: '80', owner: 'nginx', domains: 'shop.example.com, www.shop.example.com', serverId: srv?.id ?? '' } } : ok('ports')
      })(),
      bad ? { key: 'disk', state: 'warn', code: '', note: 'diskLow', fix: 'prune', params: { free: '1480' } } : ok('disk', { free: '51234' }),
      p?.target?.setupDone ? ok('proxy') : ok('proxy', {}, 'willInstall'),
      p?.target?.domain ? ok('dns', { domain: p.target.domain }, bad ? 'behindCloudflare' : '') : { key: 'dns', state: 'skip', code: '', note: '', fix: '', params: {} },
    ]
    return { ready: !checks.some((c) => c.state === 'fail'), checks, checkedAt: Date.now() }
  },
  'Deploys.Deploy': (tid: string) => {
    const p = db.projects.find((x) => x.target?.id === tid)
    return startRun(tid, p?.target.setupDone ? 'deploy' : 'setup')
  },
  'Deploys.Rollback': (tid: string, v: string) => startRun(tid, 'rollback', v),
  'Deploys.Operate': (tid: string, kind: string) => startRun(tid, kind),
  'Deploys.Cancel': () => {},
  'Deploys.Active': (tid: string) => {
    const run = db.runs.find((r) => r.targetId === tid && r.status === 'running')
    return run ? { run, lines: db.logs[run.id] } : null
  },
  'Deploys.ActiveRuns': () => db.runs.filter((r) => r.status === 'running'),
  'Deploys.Run': (rid: string) => {
    const r = db.runs.find((x) => x.id === rid)
    return r ? { ...r } : null
  },
  'Deploys.RunLog': (rid: string) => db.logs[rid] ?? [],
  'Deploys.Runs': (f: any) => db.runs.filter((r) => (!f?.projectId || r.projectId === f.projectId) && (!f?.targetId || r.targetId === f.targetId) && (!f?.status || r.status === f.status)).slice(0, f?.limit || 200),
  'Deploys.Versions': (tid: string) => db.runs.filter((r) => r.targetId === tid && r.status === 'success' && ['setup', 'deploy', 'rollback'].includes(r.kind)),
  'Deploys.StartAppLogs': async (tid: string) => {
    const msgs = ['GET / 200 12ms', 'GET /menu 200 31ms', 'POST /api/cart 201 48ms', 'GET /checkout 200 22ms']
    for (let i = 0; i < 12; i++) {
      await wait(500)
      Events.Emit('app:log', { targetId: tid, lines: [`${new Date().toISOString()} ${msgs[i % msgs.length]}`] })
    }
  },
  'Deploys.StopAppLogs': (tid: string) => Events.Emit('app:log-ended', { targetId: tid }),
}

export async function call(name: string, args: unknown[]) {
  await wait(80)
  const fn = handlers[name]
  if (!fn) {
    console.warn('[mock] no handler for', name)
    return null
  }
  return structuredClone(await fn(...args))
}
