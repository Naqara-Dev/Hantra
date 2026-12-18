<script lang="ts">
  import { t } from '../i18n.svelte'
  import { updates } from '../stores/update.svelte'
  import { isPortal } from '../portal.svelte'
  import Dialog from './Dialog.svelte'
  import ErrorCard from './ErrorCard.svelte'
  import CopyField from './CopyField.svelte'
  import { parseNotes } from '../notes'

  const st = $derived(updates.status)
  // The portal can't replace the app on the computer it runs on.
  const canApply = $derived(!!st?.canApply && !isPortal)
  const notes = $derived(parseNotes(st?.notes ?? ''))
  const pct = $derived(updates.progress < 0 ? -1 : Math.round(updates.progress * 100))
</script>

{#snippet part(p: import('../notes').Inline)}
  {#if p.kind === 'bold'}<strong>{p.text}</strong>{:else if p.kind === 'code'}<code>{p.text}</code>{:else if p.kind === 'link'}<a href={p.href} target="_blank" rel="noreferrer">{p.text}</a>{:else}{p.text}{/if}
{/snippet}

{#if st?.available}
  <Dialog bind:open={updates.open} title={t('update.title', { version: st.latest })} width={520}>
    <p class="muted">{t('update.current', { version: st.current })}</p>
    {#if notes.length}
      <div class="notes selectable">
        {#each notes as b, i (i)}
          {#if b.kind === 'heading'}
            <h3>{#each b.parts as p, j (j)}{@render part(p)}{/each}</h3>
          {:else if b.kind === 'list'}
            <ul>{#each b.items as item, j (j)}<li>{#each item as p, k (k)}{@render part(p)}{/each}</li>{/each}</ul>
          {:else}
            <p>{#each b.parts as p, j (j)}{@render part(p)}{/each}</p>
          {/if}
        {/each}
      </div>
    {:else}
      <p class="small"><a href={st.url} target="_blank" rel="noreferrer">{t('update.seeChanges')}</a></p>
    {/if}

    {#if updates.applying}
      <div class="progress" role="status">
        <div class="bar"><span style:width={pct < 0 || updates.phase !== 'download' ? '100%' : `${pct}%`} class:busy={pct < 0 || updates.phase !== 'download'}></span></div>
        <span class="small muted">{updates.phase === 'download' && pct >= 0 ? t('update.downloading', { pct }) : t(updates.phase === 'restart' ? 'update.restarting' : 'update.installing')}</span>
      </div>
    {:else if !canApply}
      <div class="manual">
        <p class="small">{isPortal ? t('update.onHost') : t('update.manual')}</p>
        {#if st.command && !(isPortal && st.canApply)}<CopyField value={st.command} />{/if}
      </div>
    {/if}
    {#if updates.error}<ErrorCard error={updates.error} compact />{/if}

    {#snippet actions()}
      {#if !updates.applying}
        <button class="btn ghost" onclick={() => updates.skip()}>{t('update.skip')}</button>
        <span class="spacer"></span>
        <button class="btn" onclick={() => (updates.open = false)}>{t('update.later')}</button>
        {#if canApply}
          <button class="btn primary" onclick={() => updates.apply()}>{t('update.install')}</button>
        {:else}
          <a class="btn primary" href={st.url} target="_blank" rel="noreferrer">{t('update.openRelease')}</a>
        {/if}
      {/if}
    {/snippet}
  </Dialog>
{/if}

<style>
  .notes { max-height: 320px; overflow: auto; font-size: var(--step--1); line-height: 1.55; color: var(--ink-2); padding: 4px 14px 12px; border-radius: 8px; background: var(--sunken); }
  .notes h3 { margin: 12px 0 4px; font-size: var(--step--1); font-weight: 600; color: var(--ink); }
  .notes ul { margin: 0; padding-left: 18px; display: flex; flex-direction: column; gap: 4px; }
  .notes p { margin: 10px 0 0; }
  .notes code { font-family: var(--mono); font-size: 12px; }
  .notes a { color: var(--ink); }
  .manual { display: flex; flex-direction: column; gap: 8px; }
  .progress { display: flex; flex-direction: column; gap: 6px; }
  .bar { height: 4px; border-radius: 4px; background: var(--sunken); overflow: hidden; }
  .bar span { display: block; height: 100%; background: var(--ink); transition: width 200ms; }
  .bar span.busy { animation: pulse 1.2s ease-in-out infinite; }
  @keyframes pulse { 50% { opacity: 0.4; } }
  @media (prefers-reduced-motion: reduce) { .bar span.busy { animation: none; } }
</style>
