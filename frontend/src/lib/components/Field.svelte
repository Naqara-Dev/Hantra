<script lang="ts">
  import type { Snippet } from 'svelte'
  let { label, hint = '', error = '', children, id }: { label: string; hint?: string; error?: string; children: Snippet; id?: string } = $props()
</script>

<div class="field">
  <label for={id}>{label}</label>
  {@render children()}
  {#if error}<span class="error">{error}</span>{:else if hint}<span class="hint">{hint}</span>{/if}
</div>

<style>
  .field { display: flex; flex-direction: column; gap: 6px; min-width: 0; }
  label { font-weight: 500; font-size: var(--step--1); color: var(--ink-2); }
  .hint { font-size: 12.5px; color: var(--muted); }
  .error { font-size: 12.5px; color: var(--bad); }
</style>
