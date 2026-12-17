<script lang="ts">
  import type { Snippet } from 'svelte'
  import Icon from './Icon.svelte'

  let { icon, title, text, children }: { icon: string; title: string; text: string; children?: Snippet } = $props()
</script>

<div class="empty">
  <div class="mark"><Icon name={icon} size={26} stroke={1.4} /></div>
  <h2>{title}</h2>
  <p>{text}</p>
  {#if children}<div class="actions">{@render children()}</div>{/if}
</div>

<style>
  .empty { display: flex; flex-direction: column; align-items: flex-start; gap: 8px; padding: 40px 36px; border: 1px dashed var(--line-strong); border-radius: var(--r-xl); max-width: 560px; }
  .mark { width: 48px; height: 48px; border-radius: 12px; display: grid; place-items: center; background: var(--signal-soft); color: var(--ink); margin-bottom: 8px; }
  p { color: var(--ink-2); max-width: 46ch; }
  .actions { margin-top: 12px; display: flex; gap: 8px; }
</style>
