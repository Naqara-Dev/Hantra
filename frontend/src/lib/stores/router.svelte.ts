export type Route =
  | { name: 'projects' }
  | { name: 'project'; id: string; tab?: ProjectTab; deploy?: boolean }
  | { name: 'project-new' }
  | { name: 'servers' }
  | { name: 'server'; id: string; section?: 'traffic' }
  | { name: 'server-new' }
  | { name: 'vault' }
  | { name: 'history' }
  | { name: 'settings' }

export type ProjectTab = 'overview' | 'config' | 'env' | 'history' | 'logs'

// In `npm run dev:mock`, ?route=project&id=p1&tab=env opens a screen directly.
function initialRoute(): Route {
  if (import.meta.env.MODE !== 'mock') return { name: 'projects' }
  const q = Object.fromEntries(new URLSearchParams(location.search))
  return q.route ? ({ ...q, name: q.route } as unknown as Route) : { name: 'projects' }
}

const state = $state<{ route: Route; stack: Route[] }>({ route: initialRoute(), stack: [] })

export const router = {
  get route() {
    return state.route
  },
  go(r: Route) {
    state.stack.push(state.route)
    if (state.stack.length > 30) state.stack.shift()
    state.route = r
    document.getElementById('main')?.scrollTo({ top: 0 })
  },
  back(fallback: Route) {
    state.route = state.stack.pop() ?? fallback
  },
  section(): string {
    const n = state.route.name
    if (n.startsWith('project')) return 'projects'
    if (n.startsWith('server')) return 'servers'
    return n
  },
}
