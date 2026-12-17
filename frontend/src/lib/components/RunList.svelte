<script lang="ts">
  import { Deploys, type Run } from '../api'
  import { t, tk, fmtRelative, fmtDate, fmtDuration } from '../i18n.svelte'
  import Icon from './Icon.svelte'
  import StatusBadge from './StatusBadge.svelte'
  import LogViewer from './LogViewer.svelte'

  let {
    items,
    currentVersion = '',
    liveByTarget,
    showProject = false,
    onrollback,
    onproject,
  }: {
    items: Run[]
    currentVersion?: string
    /** Live version per target, for lists that span projects. */
    liveByTarget?: Record<string, string>
    showProject?: boolean
    onrollback?: (r: Run) => void
    onproject?: (r: Run) => void
  } = $props()

  let open = $state<string | null>(null)
  let lines = $state<string[]>([])

  async function toggle(r: Run) {
    if (open === r.id) {
      open = null
      return
    }
    open = r.id
    lines = (await Deploys.RunLog(r.id)) ?? []
  }
</script>

<div class="list">
  {#each items as r (r.id)}
    {@const deployed = r.status === 'success' && (r.kind === 'deploy' || r.kind === 'setup' || r.kind === 'rollback')}
    {@const live = liveByTarget ? liveByTarget[r.targetId] : currentVersion}
    <div class="item">
      <div class="run">
        <StatusBadge status={r.status} />
        <div class="what">
          <strong>{tk('runKind.' + r.kind)}</strong>
          {#if showProject && r.projectName}
            <button class="proj" onclick={() => onproject?.(r)}>{r.projectName}</button>
          {/if}
          {#if r.version}<span class="mono ver">{r.version}</span>{/if}
          {#if r.version && r.version === live && deployed}<span class="live">{t('history.live')}</span>{/if}
          {#if r.commitInfo}<span class="muted subject">{r.commitInfo}</span>{/if}
        </div>
        <div class="when small muted" title={fmtDate(r.startedAt)}>
          {fmtRelative(r.startedAt)}
          {#if r.finishedAt}<span>{fmtDuration(r.finishedAt - r.startedAt)}</span>{/if}
        </div>
        <div class="acts">
          {#if onrollback && deployed && r.version !== live}
            <button class="btn sm" onclick={() => onrollback?.(r)}><Icon name="rollback" size={14} />{t('history.rollback')}</button>
          {/if}
          <button class="btn ghost sm" onclick={() => toggle(r)} aria-expanded={open === r.id}>{open === r.id ? t('history.hideLog') : t('history.showLog')}</button>
        </div>
      </div>
      {#if r.status === 'failed' && r.errorCode}
        <div class="small err">{tk(`error.${r.errorCode}.title`, r.errorParams ?? {}, r.errorCode)}</div>
      {/if}
      {#if open === r.id}<div class="log"><LogViewer {lines} height={260} follow={false} /></div>{/if}
    </div>
  {/each}
</div>

<style>
  .item { padding: 12px 16px; display: flex; flex-direction: column; gap: 6px; }
  .run { display: grid; grid-template-columns: 110px minmax(0, 1fr) 118px 228px; gap: 16px; align-items: center; }
  .what { display: flex; align-items: baseline; gap: 10px; min-width: 0; }
  .what strong { font-weight: 600; white-space: nowrap; }
  .ver { font-size: 12.5px; color: var(--ink-2); }
  .subject { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font-size: var(--step--1); }
  .proj { border: 0; background: none; padding: 0; font: inherit; color: var(--ink-2); text-decoration: underline; text-decoration-color: var(--line-strong); text-underline-offset: 3px; cursor: pointer; white-space: nowrap; }
  .live { font-size: 12px; font-weight: 500; padding: 1px 8px; border-radius: 10px; background: var(--signal-soft); color: var(--ink); white-space: nowrap; }
  .when { display: flex; flex-direction: column; align-items: flex-end; font-variant-numeric: tabular-nums; }
  .acts { display: flex; gap: 6px; justify-content: flex-end; }
  .err { color: var(--bad); padding-left: 126px; }
  .log { margin-top: 6px; }
  @media (max-width: 760px) {
    .run { grid-template-columns: auto minmax(0, 1fr); gap: 8px 12px; }
    .when { grid-column: 2; }
    .acts { grid-column: 1 / -1; justify-content: flex-start; }
  }
</style>
