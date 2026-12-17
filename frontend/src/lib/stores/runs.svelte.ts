import { Events } from '@wailsio/runtime'
import { Deploys, type FinishedEvent, type LogEvent, type Run, type StageEvent } from '../api'

/** Live state for runs this window knows about, keyed by run id. */
export interface LiveRun {
  run: Run
  lines: string[]
  finished: FinishedEvent | null
}

const state = $state<{ byId: Record<string, LiveRun>; byTarget: Record<string, string> }>({ byId: {}, byTarget: {} })
const listeners = new Set<(e: FinishedEvent) => void>()
let started = false

export const runs = {
  get byId() {
    return state.byId
  },
  start() {
    if (started) return
    started = true
    Events.On('deploy:log', (ev) => {
      const d = ev.data as LogEvent
      const r = state.byId[d.runId]
      if (r && d.lines) {
        r.lines.push(...d.lines)
        if (r.lines.length > 20000) r.lines.splice(0, r.lines.length - 20000)
      }
    })
    Events.On('deploy:stage', (ev) => {
      const d = ev.data as StageEvent
      const r = state.byId[d.runId]
      if (r) {
        r.run.stage = d.stage
        r.run.stages = d.stages
      }
    })
    Events.On('deploy:finished', async (ev) => {
      const d = ev.data as FinishedEvent
      const r = state.byId[d.runId]
      if (r) {
        r.finished = d
        const fresh = await Deploys.Run(d.runId)
        if (fresh) r.run = fresh
      }
      listeners.forEach((fn) => fn(d))
    })
  },
  /** Begin tracking a run that was just started. */
  async track(runId: string): Promise<LiveRun | null> {
    const run = await Deploys.Run(runId)
    if (!run) return null
    state.byId[runId] = { run, lines: [], finished: null }
    state.byTarget[run.targetId] = runId
    return state.byId[runId]
  },
  /** Attach to whatever is running (or ran last in this session) for a target. */
  async forTarget(targetId: string): Promise<LiveRun | null> {
    const active = await Deploys.Active(targetId)
    if (active?.run) {
      const id = active.run.id
      if (!state.byId[id]) state.byId[id] = { run: active.run, lines: active.lines ?? [], finished: null }
      state.byTarget[targetId] = id
      return state.byId[id]
    }
    const id = state.byTarget[targetId]
    return id ? state.byId[id] : null
  },
  current(targetId: string): LiveRun | null {
    const id = state.byTarget[targetId]
    return id ? state.byId[id] : null
  },
  dismiss(targetId: string) {
    const id = state.byTarget[targetId]
    if (id && state.byId[id]?.finished) delete state.byTarget[targetId]
  },
  onFinished(fn: (e: FinishedEvent) => void) {
    listeners.add(fn)
    return () => listeners.delete(fn)
  },
}
