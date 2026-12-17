<script lang="ts">
  let { options, value = $bindable(), label, onchange }: { options: { id: string; label: string }[]; value: string; label: string; onchange?: (id: string) => void } = $props()
</script>

<div class="seg" role="radiogroup" aria-label={label}>
  {#each options as o (o.id)}
    <button role="radio" aria-checked={value === o.id} onclick={() => (onchange ? onchange(o.id) : (value = o.id))}>{o.label}</button>
  {/each}
</div>

<style>
  .seg { display: inline-flex; padding: 2px; gap: 2px; border-radius: 9px; background: var(--sunken); box-shadow: inset 0 0 0 1px var(--line); }
  button { display: inline-flex; align-items: center; gap: 6px; height: 26px; border: 0; background: none; padding: 0 12px; border-radius: 7px; color: var(--muted); font-size: var(--step--1); font-weight: 500; cursor: pointer; transition: color 120ms, background 120ms; }
  button:hover { color: var(--ink); }
  button[aria-checked='true'] { background: var(--raised); color: var(--ink); box-shadow: var(--shadow-sm), 0 0 0 1px var(--line); }
</style>
