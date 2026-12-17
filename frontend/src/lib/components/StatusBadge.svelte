<script lang="ts">
  import { tk } from '../i18n.svelte'
  import Icon from './Icon.svelte'
  let { status, compact = false }: { status: string; compact?: boolean } = $props()
  const icon = $derived(status === 'success' ? 'circle-check' : status === 'failed' ? 'circle-x' : status === 'cancelled' ? 'circle-slash' : 'circle-dashed')
</script>

<span class="badge {status}" title={compact ? tk('status.' + status) : undefined}>
  {#if status === 'running'}<span class="spin"></span>{:else}<Icon name={icon} size={15} stroke={1.8} />{/if}
  {#if !compact}<span>{tk('status.' + status)}</span>{/if}
</span>

<style>
  .badge { display: inline-flex; align-items: center; gap: 6px; font-size: var(--step--1); font-weight: 500; color: var(--ink-2); white-space: nowrap; }
  .success :global(svg) { color: var(--ok); }
  .failed { color: var(--bad); }
  .cancelled :global(svg) { color: var(--muted); }
  .running { color: color-mix(in srgb, var(--signal-line) 75%, var(--ink)); }
  .spin { width: 13px; height: 13px; }
</style>
