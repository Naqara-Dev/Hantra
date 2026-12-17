// Vite plugins that swap the generated Wails bindings and runtime:
//   mockBackend: in-browser fakes for `npm run dev:mock`, no Go needed.
//   portalBackend: HTTP calls to Hantra's web portal for the browser build.
import { readFileSync } from 'node:fs'
import { resolve } from 'node:path'
import type { Plugin } from 'vite'

const BINDING = /bindings\/hantra\/internal\/app\/(\w+)(\.ts|\.js)?$/

export function mockBackend(root: string): Plugin {
  return shim(root, 'hantra-mock-backend', 'src/mock/runtime.ts', 'src/mock/backend.ts')
}

export function portalBackend(root: string): Plugin {
  return shim(root, 'hantra-portal-backend', 'src/portal/runtime.ts', 'src/portal/client.ts')
}

function shim(root: string, name: string, runtime: string, backend: string): Plugin {
  return {
    name,
    enforce: 'pre',
    resolveId(source) {
      if (source === '@wailsio/runtime') return resolve(root, runtime)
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
        // Forward slashes and a quoted string, so Windows paths stay intact.
        `import { call } from ${JSON.stringify(resolve(root, backend).replaceAll('\\', '/'))}`,
        ...names.map((n) => `export function ${n}(...a) { return call('${service}.${n}', a) }`),
      ].join('\n')
    },
  }
}
