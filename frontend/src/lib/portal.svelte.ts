// The web portal: the same interface in a browser, served by Hantra itself.
// `isPortal` is fixed at build time, so the desktop build drops this code.
// In `npm run dev:mock`, add ?portal to preview it.

export const isPortal =
  import.meta.env.MODE === 'portal' ||
  (import.meta.env.MODE === 'mock' && typeof location !== 'undefined' && new URLSearchParams(location.search).has('portal'))

export const portalState = $state({ checked: !isPortal, signedIn: !isPortal, offline: false, version: '' })

const json = { 'Content-Type': 'application/json', 'X-Hantra': '1' }

async function events(on: boolean) {
  if (import.meta.env.MODE !== 'portal') return
  const rt = await import('../portal/runtime')
  rt.connectEvents(on)
}

/** Asks the portal whether this browser is signed in. */
export async function checkSession() {
  if (import.meta.env.MODE === 'mock') {
    portalState.signedIn = sessionStorage.getItem('mock-portal') === '1'
    portalState.checked = true
    return
  }
  try {
    const r = await fetch('/api/session', { credentials: 'same-origin' })
    const s = (await r.json()) as { signedIn: boolean; version: string }
    portalState.signedIn = s.signedIn
    portalState.version = s.version
    portalState.offline = false
  } catch {
    portalState.offline = true
  }
  portalState.checked = true
  await events(portalState.signedIn)
}

/** Signs in; throws {code, params} like any other call. */
export async function signIn(password: string) {
  if (import.meta.env.MODE === 'mock') {
    await new Promise((r) => setTimeout(r, 500))
    if (password !== 'correct horse') throw { cause: { code: 'PORTAL_BAD_PASSWORD', params: {} } }
    sessionStorage.setItem('mock-portal', '1')
    portalState.signedIn = true
    return
  }
  const r = await fetch('/api/login', { method: 'POST', credentials: 'same-origin', headers: json, body: JSON.stringify({ password }) })
  if (!r.ok) {
    let body: { code?: string; params?: Record<string, string> } = {}
    try {
      body = await r.json()
    } catch {
      /* a proxy answered */
    }
    throw { cause: { code: body.code ?? 'UNKNOWN', params: body.params ?? {}, detail: `HTTP ${r.status}` } }
  }
  portalState.signedIn = true
  await events(true)
}

export async function signOut() {
  if (import.meta.env.MODE === 'mock') sessionStorage.removeItem('mock-portal')
  else await fetch('/api/logout', { method: 'POST', credentials: 'same-origin', headers: json, body: '{}' }).catch(() => {})
  await events(false)
  portalState.signedIn = false
}

/** Reads a file the user picked in the browser, with a size limit. */
export function readTextFile(file: File, max: number): Promise<string> {
  if (file.size > max) return Promise.reject({ cause: { code: 'INVALID_INPUT', params: { field: 'file', reason: 'tooLong', max: String(max) } } })
  return file.text()
}

/** Lets the user choose a file in the browser; resolves null on cancel. */
export function chooseFile(max: number, accept = ''): Promise<{ name: string; text: string } | null> {
  return new Promise((resolve, reject) => {
    const input = document.createElement('input')
    input.type = 'file'
    if (accept) input.accept = accept
    input.onchange = () => {
      const f = input.files?.[0]
      if (!f) return resolve(null)
      readTextFile(f, max).then((text) => resolve({ name: f.name, text }), reject)
    }
    input.oncancel = () => resolve(null)
    input.click()
  })
}
