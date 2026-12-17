// Vite plugin for `npm run dev:mock`: replaces the generated Wails bindings
// and runtime with in-browser fakes so the UI can be developed without Go.
import { readFileSync } from 'node:fs'
import { resolve } from 'node:path'
import type { Plugin } from 'vite'

const BINDING = /bindings\/hantra\/internal\/app\/(\w+)(\.ts|\.js)?$/

export function mockBackend(root: string): Plugin {
  return {
    name: 'hantra-mock-backend',
    enforce: 'pre',
    resolveId(source) {
      if (source === '@wailsio/runtime') return resolve(root, 'src/mock/runtime.ts')
      const m = source.match(BINDING)
      if (m) return `\0mock-binding:${m[1]}`
    },
    // Regenerated bindings: drop the fake modules and reload the page.
    configureServer(server) {
      const dir = resolve(root, 'bindings/hantra/internal/app')
      server.watcher.add(dir)
      server.watcher.on('change', (file) => {
        if (!file.startsWith(dir)) return
        for (const m of server.moduleGraph.idToModuleMap.values()) {
          if (m.id?.startsWith('\0mock-binding:')) server.moduleGraph.invalidateModule(m)
        }
        server.ws.send({ type: 'full-reload' })
      })
    },
    load(id) {
      if (!id.startsWith('\0mock-binding:')) return
      const svc = id.slice('\0mock-binding:'.length)
      const file = resolve(root, `bindings/hantra/internal/app/${svc}.ts`)
      const src = readFileSync(file, 'utf8')
      const names = [...src.matchAll(/^export function (\w+)/gm)].map((m) => m[1])
      const service = svc[0].toUpperCase() + svc.slice(1)
      return [
        `import { call } from '${resolve(root, 'src/mock/backend.ts')}'`,
        ...names.map((n) => `export function ${n}(...a) { return call('${service}.${n}', a) }`),
      ].join('\n')
    },
  }
}
