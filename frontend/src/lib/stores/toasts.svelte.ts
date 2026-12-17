export interface Toast {
  id: number
  kind: 'ok' | 'bad' | 'info'
  text: string
}

let seq = 0
const state = $state<{ items: Toast[] }>({ items: [] })

export const toasts = {
  get items() {
    return state.items
  },
  push(text: string, kind: Toast['kind'] = 'ok', ms = 3600) {
    const id = ++seq
    state.items.push({ id, kind, text })
    setTimeout(() => toasts.dismiss(id), ms)
  },
  dismiss(id: number) {
    const i = state.items.findIndex((x) => x.id === id)
    if (i >= 0) state.items.splice(i, 1)
  },
}
