// Dev-only stand-in for @wailsio/runtime, used by `npm run dev:mock`.
type Handler = (ev: { name: string; data: unknown }) => void
const handlers = new Map<string, Set<Handler>>()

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
    handlers.get(name)?.forEach((fn) => fn({ name, data }))
  },
}

// In a browser a new tab is the right thing; the desktop build opens the
// system browser instead.
export const Browser = {
  OpenURL(url: string | URL) {
    window.open(url.toString(), '_blank', 'noopener,noreferrer')
  },
}
