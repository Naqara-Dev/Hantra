import { defineConfig } from 'vite'
import { svelte } from '@sveltejs/vite-plugin-svelte'
import wails from '@wailsio/runtime/plugins/vite'
import { mockBackend, portalBackend } from './mock/plugin.ts'

// Modes:
//   production / development  the desktop window, talking to Go through Wails
//   portal                    the same interface for browsers, served by `hantra serve`
//   mock                      in-browser fakes for UI work without Go
export default defineConfig(({ mode }) => ({
  server: {
    host: '127.0.0.1',
    port: Number(process.env.WAILS_VITE_PORT) || 9245,
    strictPort: mode !== 'mock',
    // `npm run dev:portal` talks to a running `hantra serve` on the default port.
    proxy: mode === 'portal' ? { '/api': { target: 'http://127.0.0.1:7420' } } : undefined,
  },
  build: mode === 'portal' ? { outDir: 'dist-portal', emptyOutDir: true } : undefined,
  plugins:
    mode === 'mock'
      ? [mockBackend(import.meta.dirname), svelte()]
      : mode === 'portal'
        ? [portalBackend(import.meta.dirname), svelte()]
        : [svelte(), wails('./bindings')],
}))
