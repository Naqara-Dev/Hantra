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
