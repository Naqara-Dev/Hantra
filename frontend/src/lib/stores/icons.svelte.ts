import { Projects } from '../api'

// Project favicons as data: URLs, fetched once per project per session.
const cache = $state<Record<string, string>>({})
const pending = new Set<string>()

export const icons = {
  get(projectId: string): string {
    if (!(projectId in cache) && !pending.has(projectId)) {
      pending.add(projectId)
      Projects.Icon(projectId)
        .then((u) => (cache[projectId] = u ?? ''))
        .catch(() => (cache[projectId] = ''))
        .finally(() => pending.delete(projectId))
    }
    return cache[projectId] ?? ''
  },
  /** Forget a project's icon, for example after its folder changed. */
  forget(projectId: string) {
    delete cache[projectId]
  },
}
