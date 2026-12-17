<script lang="ts">
  import { toasts } from '../stores/toasts.svelte'
  import Icon from './Icon.svelte'
</script>

<div class="toasts" aria-live="polite">
  {#each toasts.items as item (item.id)}
    <div class="toast {item.kind}">
      <Icon name={item.kind === 'bad' ? 'alert' : item.kind === 'info' ? 'info' : 'check'} size={16} />
      <span>{item.text}</span>
    </div>
  {/each}
</div>

<style>
  .toasts { position: fixed; bottom: 20px; right: 20px; z-index: 60; display: flex; flex-direction: column; gap: 8px; align-items: flex-end; pointer-events: none; }
  .toast { display: flex; align-items: center; gap: 9px; padding: 10px 14px; border-radius: var(--r-lg); background: var(--ink); color: var(--bg); box-shadow: var(--shadow-pop); font-weight: 500; max-width: 420px; animation: in 180ms ease-out; }
  .toast.ok :global(svg) { color: var(--signal); }
  .toast.bad :global(svg) { color: #ef8a76; }
  @keyframes in { from { opacity: 0; transform: translateY(8px); } }
</style>
