<script lang="ts">
  import { t } from '../i18n.svelte'
  import { updates } from '../stores/update.svelte'
  import { isPortal } from '../portal.svelte'
  import Dialog from './Dialog.svelte'
  import ErrorCard from './ErrorCard.svelte'
  import CopyField from './CopyField.svelte'

  const st = $derived(updates.status)
  // The portal can't replace the app on the computer it runs on.
  const canApply = $derived(!!st?.canApply && !isPortal)
  const pct = $derived(updates.progress < 0 ? -1 : Math.round(updates.progress * 100))
</script>

{#if st?.available}
  <Dialog bind:open={updates.open} title={t('update.title', { version: st.latest })} width={520}>
    <p class="muted">{t('update.current', { version: st.current })}</p>
    {#if st.notes}<div class="notes selectable">{st.notes}</div>{/if}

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
  .notes { max-height: 220px; overflow: auto; white-space: pre-wrap; font-size: var(--step--1); line-height: 1.55; color: var(--muted); padding: 10px 12px; border-radius: 8px; background: var(--sunken); }
  .manual { display: flex; flex-direction: column; gap: 8px; }
  .progress { display: flex; flex-direction: column; gap: 6px; }
  .bar { height: 4px; border-radius: 4px; background: var(--sunken); overflow: hidden; }
  .bar span { display: block; height: 100%; background: var(--ink); transition: width 200ms; }
  .bar span.busy { animation: pulse 1.2s ease-in-out infinite; }
  @keyframes pulse { 50% { opacity: 0.4; } }
  @media (prefers-reduced-motion: reduce) { .bar span.busy { animation: none; } }
</style>
