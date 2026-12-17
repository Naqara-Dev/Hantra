// Browser build: every bound call becomes POST /api/call on Hantra's web
// portal. Errors arrive as {code, params, detail}, the same shape Wails
// gives the desktop window, so the rest of the app cannot tell the difference.
import { portalState } from '../lib/portal.svelte'

export class CallError extends Error {
  cause: { code: string; params?: Record<string, string>; detail?: string }
  constructor(cause: { code: string; params?: Record<string, string>; detail?: string }) {
    super(cause.code)
    this.cause = cause
  }
}

export async function call(method: string, args: unknown[]): Promise<unknown> {
  let res: Response
  try {
    res = await fetch('/api/call', {
      method: 'POST',
      credentials: 'same-origin',
      headers: { 'Content-Type': 'application/json', 'X-Hantra': '1' },
      body: JSON.stringify({ method, args: args.map((a) => (a === undefined ? null : a)) }),
    })
  } catch (e) {
    portalState.offline = true
    throw new CallError({ code: 'PORTAL_OFFLINE', detail: String(e) })
  }
  portalState.offline = false
  if (res.ok) return ((await res.json()) as { result: unknown }).result
  let body: { code?: string; params?: Record<string, string>; detail?: string } = {}
  try {
    body = await res.json()
  } catch {
    /* not JSON: a proxy in between answered */
  }
  if (res.status === 401 || body.code === 'PORTAL_SIGN_IN') portalState.signedIn = false
  throw new CallError({ code: body.code ?? 'UNKNOWN', params: body.params ?? {}, detail: body.detail ?? `HTTP ${res.status}` })
}
