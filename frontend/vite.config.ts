import { defineConfig } from 'vite'
import { svelte } from '@sveltejs/vite-plugin-svelte'
import wails from '@wailsio/runtime/plugins/vite'
import { mockBackend } from './mock/plugin.ts'

export default defineConfig(({ mode }) => ({
  server: {
    host: '127.0.0.1',
    port: Number(process.env.WAILS_VITE_PORT) || 9245,
    strictPort: mode !== 'mock',
  },
  plugins: mode === 'mock' ? [mockBackend(import.meta.dirname), svelte()] : [svelte(), wails('./bindings')],
}))
