<script lang="ts">
  import { onMount } from 'svelte'
  import { Deploys, Projects, toAppError, type AppError, type Run, type ProjectView } from '../lib/api'
  import { router } from '../lib/stores/router.svelte'
  import { runs } from '../lib/stores/runs.svelte'
  import { t } from '../lib/i18n.svelte'
  import RunList from '../lib/components/RunList.svelte'
  import EmptyState from '../lib/components/EmptyState.svelte'
  import ConfirmDialog from '../lib/components/ConfirmDialog.svelte'
  import ErrorCard from '../lib/components/ErrorCard.svelte'

  let items = $state<Run[] | null>(null)
  let projects = $state<ProjectView[]>([])
  let projectId = $state('')
  let status = $state('')
  let rollbackTo = $state<Run | null>(null)
  let err = $state<AppError | null>(null)

  async function load() {
    items = ((await Deploys.Runs({ projectId, targetId: '', status, limit: 300 })) ?? []).filter(Boolean) as Run[]
  }

  onMount(() => {
    Projects.List().then((p) => (projects = p ?? []))
    load()
    return runs.onFinished(load)
  })

  $effect(() => {
    void projectId
    void status
    load()
  })

  const current = $derived(Object.fromEntries(projects.map((p) => [p.target?.id ?? '', p.target?.currentVersion ?? ''])))

  async function rollback() {
    const r = rollbackTo!
    rollbackTo = null
    try {
      const runId = await Deploys.Rollback(r.targetId, r.version)
      await runs.track(runId)
      router.go({ name: 'project', id: r.projectId })
    } catch (e) {
      err = toAppError(e)
    }
  }
</script>

<div class="page">
  <header class="page-head">
    <div class="titles"><h1>{t('history.title')}</h1><p>{t('history.subtitle')}</p></div>
    <select class="select filter" bind:value={projectId} aria-label={t('history.filterProject')}>
      <option value="">{t('history.allProjects')}</option>
      {#each projects as p (p.id)}<option value={p.id}>{p.name}</option>{/each}
    </select>
    <select class="select filter" bind:value={status} aria-label={t('history.filterStatus')}>
      <option value="">{t('history.allStatus')}</option>
      {#each ['success', 'failed', 'running', 'cancelled'] as s (s)}<option value={s}>{t(`status.${s}` as 'status.success')}</option>{/each}
    </select>
  </header>
  {#if err}<div class="err"><ErrorCard error={err} /></div>{/if}
  {#if items && !items.length}
    <EmptyState icon="history" title={t('history.emptyTitle')} text={t('history.emptyText')} />
  {:else if items}
    {#each [items] as list}
      <RunList items={list} showProject onproject={(r) => router.go({ name: 'project', id: r.projectId })}
        liveByTarget={current} onrollback={(r) => (rollbackTo = r)} />
    {/each}
  {/if}
</div>

<ConfirmDialog open={!!rollbackTo} oncancel={() => (rollbackTo = null)} title={t('rollback.title')} confirmLabel={t('history.rollback')} onconfirm={rollback}>
  <p>{t('rollback.textProject', { version: rollbackTo?.version ?? '', project: rollbackTo?.projectName ?? '' })}</p>
</ConfirmDialog>

<style>
  .filter { width: 180px; }
  .err { margin-bottom: 20px; }
</style>
