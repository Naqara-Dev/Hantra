import { Events } from '@wailsio/runtime'
import { System, toAppError, type AppError, type UpdateStatus } from '../api'

// New versions of Hantra: what the last check found, and the update dialog.
const state = $state<{
  status: UpdateStatus | null
  open: boolean
  checking: boolean
  applying: boolean
  phase: string
  done: number
  total: number
  error: AppError | null
}>({ status: null, open: false, checking: false, applying: false, phase: '', done: 0, total: 0, error: null })

export const updates = {
  get status() {
    return state.status
  },
  /** A newer version the user hasn't skipped. */
  get waiting() {
    const s = state.status
    return !!s?.available && s.latest !== s.skipped
  },
  get open() {
    return state.open
  },
  set open(v: boolean) {
    state.open = v
    if (v) state.error = null
  },
  get checking() {
    return state.checking
  },
  get applying() {
    return state.applying
  },
  get phase() {
    return state.phase
  },
  /** Download progress from 0 to 1, or -1 when the size is unknown. */
  get progress() {
    return state.total > 0 ? state.done / state.total : -1
  },
  get error() {
    return state.error
  },
  async init() {
    state.status = await System.UpdateStatus()
    Events.On('update:available', (ev) => {
      state.status = ev.data as UpdateStatus
    })
    Events.On('update:progress', (ev) => {
      const p = ev.data as { phase: string; done: number; total: number }
      state.phase = p.phase
      state.done = p.done
      state.total = p.total
    })
  },
  async check() {
    state.checking = true
    try {
      state.status = await System.CheckUpdate()
    } finally {
      state.checking = false
    }
  },
  async apply() {
    state.error = null
    state.applying = true
    state.phase = 'download'
    state.done = state.total = 0
    try {
      // On success Hantra quits and the new version starts.
      await System.ApplyUpdate()
    } catch (e) {
      state.error = toAppError(e)
      state.applying = false
      state.phase = ''
    }
  },
  async skip() {
    const v = state.status?.latest
    if (!v) return
    await System.SetSetting('update_skip', v)
    if (state.status) state.status.skipped = v
    state.open = false
  },
  async setAuto(on: boolean) {
    await System.SetSetting('update_check', on ? '1' : '0')
    if (state.status) state.status.auto = on
  },
}
