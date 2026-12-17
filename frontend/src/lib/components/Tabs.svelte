<script lang="ts">
  let { tabs, value = $bindable() }: { tabs: { id: string; label: string; badge?: string | number }[]; value: string } = $props()

  function onKey(e: KeyboardEvent) {
    const i = tabs.findIndex((x) => x.id === value)
    if (e.key === 'ArrowRight') value = tabs[(i + 1) % tabs.length].id
    if (e.key === 'ArrowLeft') value = tabs[(i - 1 + tabs.length) % tabs.length].id
  }
</script>

<div class="tabs" role="tablist" tabindex="-1" onkeydown={onKey}>
  {#each tabs as tab (tab.id)}
    <button role="tab" aria-selected={value === tab.id} tabindex={value === tab.id ? 0 : -1} onclick={() => (value = tab.id)}>
      {tab.label}
      {#if tab.badge !== undefined && tab.badge !== 0}<span class="badge">{tab.badge}</span>{/if}
    </button>
  {/each}
</div>

<style>
  .tabs { display: flex; gap: 22px; border-bottom: 1px solid var(--line); overflow-x: auto; scrollbar-width: none; }
  button { position: relative; border: 0; background: none; padding: 10px 0 12px; color: var(--muted); font-weight: 500; cursor: pointer; display: inline-flex; gap: 6px; align-items: center; white-space: nowrap; flex: none; }
  button:hover { color: var(--ink); }
  button[aria-selected='true'] { color: var(--ink); }
  button[aria-selected='true']::after { content: ''; position: absolute; left: 0; right: 0; bottom: 0; height: 2px; background: var(--ink); border-radius: 2px; }
  .badge { font-size: 11.5px; padding: 0 6px; border-radius: 9px; background: var(--sunken); color: var(--ink-2); font-variant-numeric: tabular-nums; }
</style>
