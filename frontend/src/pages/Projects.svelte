<script lang="ts">
  import { onMount } from 'svelte'
  import { Projects, type ProjectView } from '../lib/api'
  import { router } from '../lib/stores/router.svelte'
  import { runs } from '../lib/stores/runs.svelte'
  import { t, tk, fmtRelative } from '../lib/i18n.svelte'
  import Icon from '../lib/components/Icon.svelte'
  import Avatar from '../lib/components/Avatar.svelte'
  import { icons } from '../lib/stores/icons.svelte'
  import EmptyState from '../lib/components/EmptyState.svelte'
  import StatusBadge from '../lib/components/StatusBadge.svelte'

  let list = $state<ProjectView[] | null>(null)

  async function load() {
    list = (await Projects.List()) ?? []
  }

  onMount(() => {
    load()
    return runs.onFinished(() => load())
  })

  function source(p: ProjectView) {
    if (p.sourceType === 'git') return p.gitUrl.replace(/^https?:\/\//, '').replace(/\.git$/, '')
    if (p.sourceType === 'image') return p.image
    const parts = p.localPath.split(/[\\/]/)
    return parts.slice(-2).join('/')
  }
</script>

<div class="page">
  <header class="page-head">
    <div class="titles">
      <h1>{t('projects.title')}</h1>
      <p>{t('projects.subtitle')}</p>
    </div>
    {#if list?.length}
      <button class="btn primary" onclick={() => router.go({ name: 'project-new' })}><Icon name="plus" size={16} />{t('projects.add')}</button>
    {/if}
  </header>

  {#if list && !list.length}
    <EmptyState icon="projects" title={t('projects.emptyTitle')} text={t('projects.emptyText')}>
      <button class="btn primary" onclick={() => router.go({ name: 'project-new' })}><Icon name="plus" size={16} />{t('projects.add')}</button>
    </EmptyState>
  {:else if list}
    <div class="list">
      {#each list as p (p.id)}
        {@const live = p.target ? runs.current(p.target.id) : null}
        {@const status = live && !live.finished ? 'running' : p.lastRun?.status}
        <div class="proj" role="button" tabindex="0" onclick={() => router.go({ name: 'project', id: p.id })} onkeydown={(e) => e.key === 'Enter' && router.go({ name: 'project', id: p.id })}>
          <div class="ident">
            <Avatar name={p.name} size={32} src={icons.get(p.id)} />
            <div class="who">
              <strong>{p.name}</strong>
              <span class="small muted">{tk('framework.' + p.framework, {}, p.framework)} <span class="sep"></span> <span class="mono">{source(p)}</span></span>
            </div>
          </div>
          <div class="route" aria-label={t('projects.destination')}>
            <Icon name={p.sourceType === 'git' ? 'branch' : p.sourceType === 'image' ? 'box' : 'laptop'} size={15} />
            <span class="line" class:live={status === 'running'} class:delivered={p.target?.setupDone}></span>
            <Icon name="server" size={15} />
            <span class="dest">
              {#if p.serverName}
                <span>{p.target?.domain || p.serverHost}</span>
                <span class="small muted">{p.serverName}</span>
              {:else}
                <span class="muted">{t('projects.noServer')}</span>
              {/if}
            </span>
          </div>
          <div class="state">
            {#if status}
              <StatusBadge {status} />
              <span class="small muted">{status === 'running' ? t('status.inProgress') : fmtRelative(p.lastRun?.finishedAt || p.lastRun?.startedAt || 0)}</span>
            {:else}
              <span class="small muted">{t('projects.neverDeployed')}</span>
            {/if}
          </div>
          <div class="act">
            {#if p.url && p.target?.setupDone}
              <a class="btn ghost icon" href={p.url} target="_blank" rel="noreferrer" onclick={(e) => e.stopPropagation()} title={t('deploy.openSite')} aria-label={t('deploy.openSite')}><Icon name="external" size={16} /></a>
            {/if}
            <button class="btn" disabled={!p.serverName || status === 'running'} onclick={(e) => { e.stopPropagation(); router.go({ name: 'project', id: p.id, deploy: true }) }}>
              <Icon name="deploy" size={15} />{t('deploy.action')}
            </button>
          </div>
        </div>
      {/each}
    </div>
  {/if}
</div>

<style>
  .proj { display: grid; grid-template-columns: minmax(220px, 1.2fr) minmax(220px, 1.2fr) 150px 132px; gap: 24px; align-items: center; padding: 16px 18px; cursor: pointer; transition: background 100ms; }
  .proj:hover { background: var(--hover); }
  .ident { display: flex; align-items: center; gap: 12px; min-width: 0; }
  .who { display: flex; flex-direction: column; gap: 3px; min-width: 0; }
  .who strong { font-size: var(--step-1); font-weight: 600; }
  .who .small { white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .sep { display: inline-block; width: 3px; height: 3px; border-radius: 50%; background: var(--line-strong); vertical-align: middle; margin: 0 6px; }
  .route { display: flex; align-items: center; gap: 8px; color: var(--muted); min-width: 0; }
  .line { width: 48px; flex: none; height: 2px; background: repeating-linear-gradient(90deg, var(--line-strong) 0 4px, transparent 4px 7px); }
  .line.delivered { background: var(--signal-line); }
  .line.live { background: linear-gradient(90deg, var(--signal-line) 50%, var(--line-strong) 50%); background-size: 200% 100%; animation: flow 1.2s linear infinite; }
  @keyframes flow { from { background-position: 100% 0; } to { background-position: 0 0; } }
  .dest { display: flex; flex-direction: column; min-width: 0; color: var(--ink); line-height: 1.3; }
  .dest > span { white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .state { display: flex; flex-direction: column; gap: 2px; }
  .act { display: flex; gap: 6px; justify-content: flex-end; }
  @media (max-width: 760px) {
    .proj { grid-template-columns: minmax(0, 1fr) auto; gap: 8px 12px; padding: 14px 8px; }
    .route { display: none; }
    .state { grid-column: 1; grid-row: 2; padding-left: 44px; }
    .act { grid-column: 2; grid-row: 1 / span 2; }
  }
</style>
