// Browser build stand-in for @wailsio/runtime. Events arrive from the
// portal over Server-Sent Events; the browser reconnects on its own.
type Handler = (ev: { name: string; data: unknown }) => void
const handlers = new Map<string, Set<Handler>>()
let source: EventSource | null = null

function dispatch(name: string, data: unknown) {
  handlers.get(name)?.forEach((fn) => fn({ name, data }))
}

/** Opens the event stream once signed in; closes it on sign out. */
export function connectEvents(on: boolean) {
  if (!on) {
    source?.close()
    source = null
    return
  }
  if (source) return
  source = new EventSource('/api/events', { withCredentials: true })
  source.onmessage = (m) => {
    try {
      const ev = JSON.parse(m.data) as { name: string; data: unknown }
      dispatch(ev.name, ev.data)
    } catch {
      /* ignore a malformed frame */
    }
  }
}

export const Events = {
  On(name: string, fn: Handler) {
    if (!handlers.has(name)) handlers.set(name, new Set())
    handlers.get(name)!.add(fn)
    return () => handlers.get(name)?.delete(fn)
  },
  Off(name: string) {
    handlers.delete(name)
  },
  Emit(name: string, data?: unknown) {
    dispatch(name, data)
  },
}

// In a browser a new tab is the right thing; the desktop build opens the
// system browser instead.
export const Browser = {
  OpenURL(url: string | URL) {
    window.open(url.toString(), '_blank', 'noopener,noreferrer')
  },
}
