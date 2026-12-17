import { Events } from '@wailsio/runtime'
import { System, Vault, type Settings, type SystemStatus } from '../api'
import { i18n, type Locale } from '../i18n.svelte'
import { isPortal } from '../portal.svelte'

const state = $state<{ settings: Settings | null; status: SystemStatus | null; ready: boolean; isMac: boolean }>({
  settings: null,
  status: null,
  ready: false,
  // The Mac title bar inset only exists in the desktop window.
  isMac: !isPortal && navigator.userAgent.includes('Mac'),
})

let media: MediaQueryList | null = null

function applyTheme(theme: string) {
  const dark = theme === 'dark' || (theme === 'system' && window.matchMedia('(prefers-color-scheme: dark)').matches)
  document.documentElement.dataset.theme = dark ? 'dark' : 'light'
}

export const app = {
  get settings() {
    return state.settings
  },
  get status() {
    return state.status
  },
  get ready() {
    return state.ready
  },
  get isMac() {
    return state.isMac
  },
  get vaultLocked() {
    return !!state.status?.vault.initialized && state.status.vault.locked
  },
  async init() {
    if (state.isMac) document.body.classList.add('mac')
    const s = await System.Settings()
    state.settings = s
    i18n.set((s.language as Locale) || 'en')
    applyTheme(s.theme)
    media = window.matchMedia('(prefers-color-scheme: dark)')
    media.addEventListener('change', () => state.settings && applyTheme(state.settings.theme))
    await app.refresh()
    Events.On('vault:locked', () => app.refresh())
    state.ready = true
  },
  async refresh() {
    state.status = await System.Status()
  },
  async refreshVault() {
    if (state.status) state.status.vault = await Vault.Status()
  },
  async setSetting(key: 'language' | 'theme' | 'onboarded', value: string) {
    await System.SetSetting(key, value)
    if (!state.settings) return
    if (key === 'language') {
      state.settings.language = value
      i18n.set(value as Locale)
    } else if (key === 'theme') {
      state.settings.theme = value
      applyTheme(value)
    } else {
      state.settings.onboarded = value === '1'
    }
  },
}
