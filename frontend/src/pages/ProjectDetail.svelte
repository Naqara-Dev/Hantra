<script lang="ts">
  import { onMount } from 'svelte'
  import { Projects, Deploys, Servers, System, toAppError, type AppError, type ProjectView, type Run, type Readiness, type ReadyCheck } from '../lib/api'
  import { router, type ProjectTab } from '../lib/stores/router.svelte'
  import { runs, type LiveRun } from '../lib/stores/runs.svelte'
  import { app } from '../lib/stores/app.svelte'
  import { toasts } from '../lib/stores/toasts.svelte'
  import { t, tk, fmtRelative } from '../lib/i18n.svelte'
  import Icon from '../lib/components/Icon.svelte'
  import Avatar from '../lib/components/Avatar.svelte'
  import { icons } from '../lib/stores/icons.svelte'
  import Tabs from '../lib/components/Tabs.svelte'
  import DeployPanel from '../lib/components/DeployPanel.svelte'
  import RunList from '../lib/components/RunList.svelte'
  import ErrorCard from '../lib/components/ErrorCard.svelte'
  import Dialog from '../lib/components/Dialog.svelte'
  import ConfirmDialog from '../lib/components/ConfirmDialog.svelte'
  import CopyField from '../lib/components/CopyField.svelte'
  import ReadyList from '../lib/components/ReadyList.svelte'
  import ProjectConfig from './project/ProjectConfig.svelte'
  import ProjectEnv from './project/ProjectEnv.svelte'
  import AppLogs from './project/AppLogs.svelte'

  let { id, tab: initialTab }: { id: string; tab?: ProjectTab } = $props()

  let project = $state<ProjectView | null>(null)
  let tab = $state<string>('overview')
  let live = $state<LiveRun | null>(null)
  let history = $state<Run[]>([])
  let error = $state<AppError | null>(null)
  let starting = $state(false)

  // Pre-deploy decisions
  let dnsDialog = $state<AppError | null>(null)
  let editedDialog = $state<AppError | null>(null)
  let foreignDialog = $state<AppError | null>(null)
  let takenDialog = $state<AppError | null>(null)
  let rollbackTo = $state<Run | null>(null)

  // Pre-deploy checklist
  let readiness = $state<Readiness | null>(null)
  let checking = $state(false)
  let fixing = $state('')
  let readyOpen = $state(false)
  let readyErr = $state<AppError | null>(null)

  async function load() {
    project = await Projects.Get(id)
    if (project?.target) {
      history = ((await Deploys.Runs({ projectId: '', targetId: project.target.id, status: '', limit: 100 })) ?? []).filter(Boolean) as Run[]
      live = await runs.forTarget(project.target.id)
    }
  }

  onMount(() => {
    tab = initialTab ?? 'overview'
    load().then(() => {
      if (router.route.name === 'project' && router.route.deploy) preflight()
      else if (project?.target?.serverId) check()
    })
    return runs.onFinished(async (e) => {
      if (e.projectId !== id) return
      await load()
      if (e.status === 'success') toasts.push(tk('deploy.done.' + e.kind))
    })
  })

  async function deploy(opts: { overwrite?: boolean; skipDns?: boolean; adopt?: boolean; takeOver?: boolean } = {}) {
    if (!project?.target) return
    error = null
    starting = true
    try {
      const runId = await Deploys.Deploy(project.target.id, { overwrite: !!opts.overwrite, skipDns: !!opts.skipDns, adopt: !!opts.adopt, takeOver: !!opts.takeOver })
      live = await runs.track(runId)
      tab = 'overview'
    } catch (e) {
      const err = toAppError(e)
      if (err.code === 'DNS_NOT_POINTED') dnsDialog = err
      else if (err.code === 'CONFIG_EDITED') editedDialog = err
      else if (err.code === 'CONFIG_FOREIGN') foreignDialog = err
      else if (err.code === 'SERVICE_TAKEN') takenDialog = err
      else if (err.code === 'VAULT_LOCKED') await app.refresh()
      else error = err
    } finally {
      starting = false
    }
  }

  async function check() {
    if (!project?.target) return null
    checking = true
    readyErr = null
    try {
      readiness = await Deploys.Readiness(project.target.id)
    } catch (e) {
      readyErr = toAppError(e)
    } finally {
      checking = false
    }
    return readiness
  }

  // Deploy only when nothing blocks it; otherwise show what to fix and how.
  async function preflight() {
    if (!project?.target || starting) return
    starting = true
    error = null
    const r = await check()
    starting = false
    if (r?.ready) {
      readyOpen = false
      await deploy()
    } else if (r) readyOpen = true
    else if (readyErr) error = readyErr
  }

  const sleep = (ms: number) => new Promise((r) => setTimeout(r, ms))

  async function fix(action: string, c: ReadyCheck) {
    fixing = action
    try {
      switch (action) {
        case 'pullKamal':
          await System.PullKamal()
          break
        case 'openDocker':
          await System.OpenDocker()
          // Docker takes a few seconds to start; keep checking for a while.
          for (let i = 0; i < 10; i++) {
            await sleep(3000)
            const r = await Deploys.Readiness(project!.target!.id)
            readiness = r
            if (r?.checks?.find((x) => x?.key === 'laptopDocker')?.state === 'ok') break
          }
          return
        case 'unlock':
          await app.refresh()
          break
        case 'openConfig':
          readyOpen = false
          tab = 'config'
          return
        case 'openEnv':
          readyOpen = false
          tab = 'env'
          return
        case 'openServer':
        case 'shareProxy':
          readyOpen = false
          router.go({ name: 'server', id: c.params?.serverId || target!.serverId, section: c.key === 'ports' ? 'traffic' : undefined })
          return
        case 'prune':
          readyOpen = false
          await operate('prune')
          return
      }
      await check()
    } catch (e) {
      readyErr = toAppError(e)
    } finally {
      fixing = ''
    }
  }

  async function operate(kind: string) {
    if (!project?.target) return
    error = null
    try {
      const runId = await Deploys.Operate(project.target.id, kind)
      live = await runs.track(runId)
      tab = 'overview'
      document.getElementById('main')?.scrollTo({ top: 0, behavior: 'smooth' })
    } catch (e) {
      error = toAppError(e)
    }
  }

  async function rollback() {
    if (!project?.target || !rollbackTo) return
    const version = rollbackTo.version
    rollbackTo = null
    try {
      const runId = await Deploys.Rollback(project.target.id, version)
      live = await runs.track(runId)
      tab = 'overview'
    } catch (e) {
      error = toAppError(e)
    }
  }

  async function testServer() {
    if (!project?.target?.serverId) return
    try {
      await Servers.Test(project.target.serverId)
      toasts.push(t('servers.testOk'))
      await load()
    } catch (e) {
      error = toAppError(e)
    }
  }

  const running = $derived(!!live && !live.finished && live.run.status === 'running')
  const target = $derived(project?.target)
  const canDeploy = $derived(!!target?.serverId && !running && !!project?.folderOk)
</script>

<div class="page">
  <button class="back" onclick={() => router.go({ name: 'projects' })}><Icon name="back" size={16} />{t('nav.projects')}</button>
  {#if project}
    <header class="page-head">
      <Avatar name={project.name} size={40} src={icons.get(project.id)} />
      <div class="titles">
        <h1>{project.name}</h1>
        <div class="meta">
          <span>{tk('framework.' + project.framework, {}, project.framework)}</span>
          <span class="route-mini">
            <Icon name={project.sourceType === 'git' ? 'branch' : project.sourceType === 'image' ? 'box' : 'laptop'} size={14} />
            <span class="mono">{project.sourceType === 'git' ? project.gitBranch || 'main' : project.sourceType === 'image' ? project.image.split('/').pop() : project.localPath.split(/[\\/]/).pop()}</span>
            <span class="dash" class:on={target?.setupDone}></span>
            <Icon name="server" size={14} />
            <span>{project.serverName || t('projects.noServer')}</span>
          </span>
        </div>
      </div>
      {#if project.url && target?.setupDone}
        <a class="btn" href={project.url} target="_blank" rel="noreferrer"><Icon name="external" size={15} />{t('deploy.openSite')}</a>
      {/if}
      <button class="btn deploy" disabled={!canDeploy || starting} onclick={preflight}>
        {#if starting || running}<span class="spin"></span>{:else}<Icon name="deploy" size={15} />{/if}
        {running ? t('deploy.inProgress') : starting && checking ? t('ready.checking') : t('deploy.action')}
      </button>
    </header>

    {#if !project.folderOk}
      <ErrorCard error={{ code: 'FOLDER_MISSING', params: { path: project.dir }, detail: '' }}>
        {#snippet actions()}<button class="btn sm" onclick={() => (tab = 'config')}>{t('common.change')}</button>{/snippet}
      </ErrorCard>
    {:else if !target?.serverId}
      <div class="note"><Icon name="server" size={16} /><span>{t('project.needServer')}</span> <button class="btn sm" onclick={() => (tab = 'config')}>{t('project.pickServer')}</button></div>
    {/if}

    {#if error}
      <div class="err-wrap">
        <ErrorCard {error}>
          {#snippet actions()}
            {#if error?.code === 'SERVER_NOT_READY' && target?.serverId}<button class="btn sm" onclick={() => router.go({ name: 'server', id: target!.serverId })}>{t('servers.open')}</button>{/if}
            {#if error?.code === 'BUSY'}<button class="btn sm" onclick={load}>{t('common.refresh')}</button>{/if}
          {/snippet}
        </ErrorCard>
      </div>
    {/if}

    {#if live}
      <DeployPanel
        {live}
        onclose={() => { runs.dismiss(target!.id); live = null }}
        onretry={() => deploy()}
        onoperate={operate}
        onlogs={() => (tab = 'logs')}
        ontest={testServer}
      />
    {/if}

    <Tabs bind:value={tab} tabs={[
      { id: 'overview', label: t('project.tab.overview') },
      { id: 'config', label: t('project.tab.config') },
      { id: 'env', label: t('project.tab.env'), badge: (target?.secretKeys?.length ?? 0) + Object.keys(target?.envClear ?? {}).length },
      { id: 'history', label: t('project.tab.history'), badge: history.length },
      { id: 'logs', label: t('project.tab.logs') },
    ]} />

    <div class="tabbody">
      {#if tab === 'overview'}
        <div class="overview">
          <dl class="kv-grid facts">
            <dt>{t('project.server')}</dt>
            <dd>{#if project.serverName}<button class="link" onclick={() => router.go({ name: 'server', id: target!.serverId })}>{project.serverName}</button> <span class="muted mono small">{project.serverHost}</span>{:else}<span class="muted">{t('projects.noServer')}</span>{/if}</dd>
            <dt>{t('project.address')}</dt>
            <dd>{#if project.url}<a href={project.url} target="_blank" rel="noreferrer" class="mono">{project.url.replace(/^https?:\/\//, '')}</a>{#if !target?.domain}{' '}<span class="muted small">{t('project.ipOnly')}</span>{/if}{:else}<span class="muted">{t('common.none')}</span>{/if}</dd>
            <dt>{t('project.liveVersion')}</dt>
            <dd>{#if target?.currentVersion}<span class="mono">{target.currentVersion}</span>{:else}<span class="muted">{t('projects.neverDeployed')}</span>{/if}</dd>
            <dt>{t('project.lastDeploy')}</dt>
            <dd>{project.lastRun ? fmtRelative(project.lastRun.startedAt) : t('common.none')}</dd>
            <dt>{t('project.source')}</dt>
            <dd class="mono small selectable path">{project.sourceType === 'git' ? project.gitUrl : project.sourceType === 'image' ? project.image : project.localPath}</dd>
          </dl>
          {#if target?.serverId && !running}
            <div class="section">
              <div class="section-head">
                <div><h2>{readiness?.ready === false ? t('ready.blockedTitle') : t('ready.title')}</h2>{#if readiness?.ready === false}<p>{t('ready.blockedText')}</p>{/if}</div>
                <span class="spacer"></span>
                <button class="btn ghost sm" disabled={checking} onclick={check}>{#if checking}<span class="spin"></span>{:else}<Icon name="refresh" size={14} />{/if}{t('ready.recheck')}</button>
              </div>
              {#if readyErr}<ErrorCard error={readyErr} compact />{/if}
              <ReadyList result={readiness} {checking} {fixing} onfix={fix} />
            </div>
          {/if}
          {#if history.length}
            <div class="section">
              <div class="section-head"><h2>{t('project.recent')}</h2><span class="spacer"></span><button class="btn ghost sm" onclick={() => (tab = 'history')}>{t('project.seeAll')}</button></div>
              <RunList items={history.slice(0, 5)} currentVersion={target?.currentVersion} onrollback={(r) => (rollbackTo = r)} />
            </div>
          {:else if target?.serverId}
            <div class="first">
              <h2>{t('project.firstDeployTitle')}</h2>
              <p class="muted">{t('project.firstDeployText')}</p>
            </div>
          {/if}
        </div>
      {:else if tab === 'config'}
        <ProjectConfig {project} onsaved={(p) => (project = p)} onoperate={operate} ondeleted={() => router.go({ name: 'projects' })} />
      {:else if tab === 'env' && target}
        <ProjectEnv targetId={target.id} />
      {:else if tab === 'history'}
        {#if history.length}
          <RunList items={history} currentVersion={target?.currentVersion} onrollback={(r) => (rollbackTo = r)} />
        {:else}
          <p class="muted">{t('history.empty')}</p>
        {/if}
      {:else if tab === 'logs' && target}
        <AppLogs targetId={target.id} ready={!!target.setupDone} />
      {/if}
    </div>
  {/if}
</div>

<Dialog open={readyOpen} title={t('ready.blockedTitle')} width={620} onclose={() => (readyOpen = false)}>
  <p class="muted">{t('ready.blockedText')}</p>
  {#if readyErr}<ErrorCard error={readyErr} compact />{/if}
  <ReadyList result={readiness} {checking} {fixing} onfix={fix} onlyIssues />
  {#snippet actions()}
    <button class="btn" onclick={() => (readyOpen = false)}>{t('common.close')}</button>
    <button class="btn primary" disabled={checking || !!fixing} onclick={preflight}>{#if checking}<span class="spin"></span>{/if}{readiness?.ready ? t('deploy.action') : t('ready.recheck')}</button>
  {/snippet}
</Dialog>

<Dialog open={!!dnsDialog} title={t('dns.title')} width={520} onclose={() => (dnsDialog = null)}>
  <p>{t('dns.text', { domain: dnsDialog?.params.domain ?? '' })}</p>
  <div class="record">
    <span class="small muted">{t('dns.type')}</span><code>A</code>
    <span class="small muted">{t('dns.name')}</span><code class="selectable">{dnsDialog?.params.domain}</code>
    <span class="small muted">{t('dns.value')}</span><CopyField value={dnsDialog?.params.ip ?? ''} />
  </div>
  {#if dnsDialog?.params.found}<p class="small muted">{t('dns.found', { found: dnsDialog.params.found })}</p>{/if}
  <p class="small muted">{t('dns.wait')}</p>
  {#snippet actions()}
    <button class="btn" onclick={() => { dnsDialog = null; deploy({ skipDns: true }) }}>{t('dns.skip')}</button>
    <button class="btn primary" onclick={() => { dnsDialog = null; deploy() }}>{t('dns.recheck')}</button>
  {/snippet}
</Dialog>

<ConfirmDialog open={!!editedDialog} oncancel={() => (editedDialog = null)} title={t('configEdited.title')} confirmLabel={t('configEdited.overwrite')}
  onconfirm={() => { editedDialog = null; deploy({ overwrite: true }) }}>
  <p>{t('configEdited.text', { path: editedDialog?.params.path ?? '' })}</p>
</ConfirmDialog>

<ConfirmDialog open={!!foreignDialog} oncancel={() => (foreignDialog = null)} title={t('configForeign.title')} confirmLabel={t('configForeign.adopt')}
  onconfirm={() => { foreignDialog = null; deploy({ adopt: true }) }}>
  <p>{t('configForeign.text', { path: foreignDialog?.params.path ?? '' })}</p>
</ConfirmDialog>

<ConfirmDialog open={!!takenDialog} oncancel={() => (takenDialog = null)} title={t('serviceTaken.title', { service: takenDialog?.params.service ?? '' })} confirmLabel={t('serviceTaken.confirm')}
  onconfirm={() => { takenDialog = null; deploy({ takeOver: true }) }}>
  <p>{t('serviceTaken.text')}</p>
</ConfirmDialog>

<ConfirmDialog open={!!rollbackTo} oncancel={() => (rollbackTo = null)} title={t('rollback.title')} confirmLabel={t('history.rollback')} onconfirm={rollback}>
  <p>{t('rollback.text', { version: rollbackTo?.version ?? '' })}</p>
</ConfirmDialog>

<style>
  .meta { display: flex; align-items: center; gap: 16px; color: var(--ink-2); flex-wrap: wrap; }
  .route-mini { display: inline-flex; align-items: center; gap: 7px; color: var(--muted); }
  .route-mini > span:not(.dash) { color: var(--ink-2); }
  .dash { width: 36px; height: 2px; background: repeating-linear-gradient(90deg, var(--line-strong) 0 4px, transparent 4px 7px); }
  .dash.on { background: var(--signal-line); }
  .err-wrap { margin-bottom: 20px; }
  .note { margin-bottom: 20px; align-items: center; }
  .tabbody { padding-top: 26px; }
  .overview { display: flex; flex-direction: column; gap: 36px; }
  .facts { padding: 4px 0; }
  .path { word-break: break-all; }
  .link { border: 0; background: none; padding: 0; font: inherit; font-weight: 500; color: var(--ink); text-decoration: underline; text-decoration-color: var(--line-strong); text-underline-offset: 3px; cursor: pointer; }
  .first { padding: 20px 0 0; border-top: 1px solid var(--line); display: flex; flex-direction: column; gap: 6px; max-width: 560px; }
  .record { display: grid; grid-template-columns: max-content 1fr; gap: 10px 18px; align-items: center; padding: 14px 16px; border-radius: var(--r-lg); background: var(--sunken); border: 1px solid var(--line); }
</style>
