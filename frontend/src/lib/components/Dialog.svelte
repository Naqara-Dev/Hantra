<script lang="ts">
  import type { Snippet } from 'svelte'
  import { t } from '../i18n.svelte'
  import Icon from './Icon.svelte'

  let {
    open = $bindable(false),
    title,
    width = 480,
    children,
    actions,
    onclose,
  }: { open?: boolean; title: string; width?: number; children: Snippet; actions?: Snippet; onclose?: () => void } = $props()

  let card: HTMLDivElement | undefined = $state()

  function close() {
    open = false
    onclose?.()
  }

  $effect(() => {
    if (!open) return
    const prev = document.activeElement as HTMLElement | null
    queueMicrotask(() => {
      const el = card?.querySelector<HTMLElement>('[autofocus], input, textarea, select, button.primary, button')
      el?.focus()
    })
    return () => prev?.focus?.()
  })

  function onKey(e: KeyboardEvent) {
    if (e.key === 'Escape') {
      e.stopPropagation()
      close()
    }
    if (e.key === 'Tab' && card) {
      const f = [...card.querySelectorAll<HTMLElement>('button, input, select, textarea, a[href], [tabindex]:not([tabindex="-1"])')].filter((x) => !x.hasAttribute('disabled'))
      if (!f.length) return
      if (e.shiftKey && document.activeElement === f[0]) { e.preventDefault(); f[f.length - 1].focus() }
      else if (!e.shiftKey && document.activeElement === f[f.length - 1]) { e.preventDefault(); f[0].focus() }
    }
  }
</script>

{#if open}
  <div class="scrim" role="presentation" onmousedown={(e) => e.target === e.currentTarget && close()}>
    <div class="card" role="dialog" aria-modal="true" aria-label={title} bind:this={card} style:width="{width}px" onkeydown={onKey} tabindex="-1">
      <header>
        <h2>{title}</h2>
        <button class="btn ghost icon sm" onclick={close} aria-label={t('common.close')}><Icon name="x" size={16} /></button>
      </header>
      <div class="body">{@render children()}</div>
      {#if actions}<footer>{@render actions()}</footer>{/if}
    </div>
  </div>
{/if}

<style>
  .scrim { position: fixed; inset: 0; z-index: 50; background: color-mix(in srgb, var(--ink) 28%, transparent); display: grid; place-items: center; padding: 24px; animation: fade 140ms ease-out; }
  .card { max-width: 100%; max-height: calc(100vh - 48px); display: flex; flex-direction: column; background: var(--surface); border: 1px solid var(--line); border-radius: var(--r-xl); box-shadow: var(--shadow-pop); animation: rise 160ms ease-out; }
  header { display: flex; align-items: center; gap: 12px; padding: 18px 18px 6px 22px; }
  header h2 { flex: 1; font-size: var(--step-1); }
  .body { padding: 8px 22px 18px; overflow: auto; display: flex; flex-direction: column; gap: 14px; }
  footer { display: flex; justify-content: flex-end; gap: 8px; padding: 14px 18px; border-top: 1px solid var(--line); }
  @keyframes fade { from { opacity: 0; } }
  @keyframes rise { from { opacity: 0; transform: translateY(6px) scale(0.99); } }
</style>
