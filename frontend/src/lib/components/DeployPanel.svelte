<script lang="ts">
  import { Deploys } from '../api'
  import type { LiveRun } from '../stores/runs.svelte'
  import { t, tk, fmtDuration } from '../i18n.svelte'
  import Icon from './Icon.svelte'
  import RouteLine from './RouteLine.svelte'
  import LogViewer from './LogViewer.svelte'
  import ErrorCard from './ErrorCard.svelte'

  let {
    live,
    onclose,
    onretry,
    onoperate,
    onlogs,
    ontest,
  }: {
    live: LiveRun
    onclose: () => void
    onretry: () => void
    onoperate: (kind: string) => void
    onlogs: () => void
    ontest: () => void
  } = $props()

  const run = $derived(live.run)
  const finished = $derived(live.finished || (run.status !== 'running' ? run : null))
  const status = $derived(live.finished?.status ?? run.status)
  let showLog = $state(false)
  let cancelling = $state(false)

  $effect(() => {
    if (status === 'failed' && (run.errorCode === 'BUILD_FAILED' || run.errorCode === 'UNKNOWN')) showLog = true
  })

  async function cancel() {
    cancelling = true
    try {
      await Deploys.Cancel(run.id)
    } finally {
      cancelling = false
    }
  }

  const total = $derived(run.finishedAt && run.startedAt ? fmtDuration(run.finishedAt - run.startedAt) : '')
  const url = $derived(live.finished?.url ?? '')
</script>

<section class="panel run-panel {status}" aria-live="polite">
  <header>
    <div class="titles">
      <h2>
        {#if status === 'running'}{tk('deploy.running.' + run.kind)}
        {:else if status === 'success'}{tk('deploy.done.' + run.kind)}
        {:else if status === 'cancelled'}{t('deploy.cancelled')}
        {:else}{tk('deploy.failed.' + run.kind)}{/if}
      </h2>
      <p class="small muted">
        {#if run.version}{t('deploy.versionLabel')} <span class="mono">{run.version}</span>{/if}
        {#if run.commitInfo}<span class="commit">{run.commitInfo}</span>{/if}
        {#if total}<span>{t('deploy.took', { time: total })}</span>{/if}
      </p>
    </div>
    {#if status === 'running'}
      <button class="btn" onclick={cancel} disabled={cancelling}><Icon name="stop" size={14} />{t('common.cancel')}</button>
    {:else}
      {#if status === 'success' && url && (run.kind === 'deploy' || run.kind === 'setup' || run.kind === 'rollback')}
        <a class="btn deploy" href={url} target="_blank" rel="noreferrer"><Icon name="external" size={15} />{t('deploy.openSite')}</a>
      {/if}
      <button class="btn ghost icon" onclick={onclose} aria-label={t('common.close')}><Icon name="x" size={16} /></button>
    {/if}
  </header>

  {#if run.stages?.length}
    <div class="route"><RouteLine stages={run.stages} /></div>
  {/if}

  {#if finished && status === 'failed'}
    <ErrorCard error={{ code: run.errorCode || 'UNKNOWN', params: run.errorParams ?? {}, detail: '' }}>
      {#snippet actions()}
        {#if run.errorCode === 'DEPLOY_LOCKED'}<button class="btn sm" onclick={() => onoperate('lock_release')}>{t('ops.lockRelease')}</button>{/if}
        {#if run.errorCode === 'DISK_FULL'}<button class="btn sm" onclick={() => onoperate('prune')}>{t('ops.prune')}</button>{/if}
        {#if run.errorCode === 'HEALTHCHECK_FAILED'}<button class="btn sm" onclick={onlogs}>{t('ops.openAppLogs')}</button>{/if}
        {#if run.errorCode === 'ARCH_MISMATCH' || run.errorCode === 'SSH_UNREACHABLE' || run.errorCode === 'SSH_AUTH_FAILED'}<button class="btn sm" onclick={ontest}>{t('servers.retest')}</button>{/if}
        <button class="btn sm primary" onclick={onretry}><Icon name="refresh" size={14} />{t('deploy.retry')}</button>
      {/snippet}
    </ErrorCard>
  {:else if status === 'cancelled'}
    <div class="note"><Icon name="info" size={16} /><div>{t('deploy.cancelledText')} <button class="link" onclick={() => onoperate('lock_release')}>{t('ops.lockRelease')}</button></div></div>
  {/if}

  <div class="logs">
    <button class="disclose" onclick={() => (showLog = !showLog)} aria-expanded={showLog}>
      <Icon name={showLog ? 'chevron-down' : 'chevron'} size={14} />{t('deploy.details')}
      <span class="muted small">{t('deploy.lines', { n: live.lines.length })}</span>
    </button>
    {#if showLog}<LogViewer lines={live.lines} height={300} />{/if}
  </div>
</section>

<style>
  .run-panel { padding: 20px 22px 18px; display: flex; flex-direction: column; gap: 18px; margin-bottom: 28px; border-color: var(--line-strong); }
  .run-panel.running { box-shadow: 0 0 0 3px var(--signal-soft); border-color: var(--signal-line); }
  header { display: flex; align-items: flex-start; gap: 10px; }
  .titles { flex: 1; min-width: 0; display: flex; flex-direction: column; gap: 4px; }
  .titles p { display: flex; gap: 12px; flex-wrap: wrap; }
  .commit { max-width: 40ch; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .route { padding: 6px 0 0; }
  .disclose { display: inline-flex; align-items: center; gap: 6px; padding: 0; border: 0; background: none; color: var(--ink-2); font-weight: 500; cursor: pointer; }
  .logs { display: flex; flex-direction: column; gap: 10px; }
  .link { border: 0; background: none; padding: 0; color: var(--ink); text-decoration: underline; cursor: pointer; font: inherit; }
</style>
