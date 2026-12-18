<script lang="ts">
  import { onMount, untrack } from 'svelte'
  import { Projects, Servers, toAppError, type AppError, type ProjectView, type ServerView, type GitCredential } from '../../lib/api'
  import { t, tk } from '../../lib/i18n.svelte'
  import { toasts } from '../../lib/stores/toasts.svelte'
  import Field from '../../lib/components/Field.svelte'
  import Dialog from '../../lib/components/Dialog.svelte'
  import FolderInput from '../../lib/components/FolderInput.svelte'
  import ErrorCard from '../../lib/components/ErrorCard.svelte'
  import Icon from '../../lib/components/Icon.svelte'
  import Segmented from '../../lib/components/Segmented.svelte'
  import ConfirmDialog from '../../lib/components/ConfirmDialog.svelte'
  import { fieldError, issueMsg, onField } from '../../lib/forms'
  import * as v from '../../lib/validate'
  import { stacks, stackGroups, usesPM } from '../../lib/stacks'
  import { isPortal } from '../../lib/portal.svelte'
  import WebServerBlock from '../../lib/components/WebServerBlock.svelte'

  let { project, onsaved, onoperate, ondeleted }: {
    project: ProjectView
    onsaved: (p: ProjectView) => void
    onoperate: (kind: string) => void
    ondeleted: () => void
  } = $props()

  // The form edits a copy; the parent remounts this tab when the project changes.
  const p0 = untrack(() => project)
  let form = $state({
    name: p0.name, framework: p0.framework, packageManager: p0.packageManager || 'npm', appPort: p0.appPort,
    healthcheckPath: p0.healthcheckPath, dockerfileMode: p0.dockerfileMode, gitBranch: p0.gitBranch, gitCredRef: p0.gitCredRef,
    localPath: p0.localPath, image: p0.image ?? '', serverId: p0.target?.serverId ?? '', serviceName: p0.target?.serviceName ?? '',
    domain: p0.target?.domain ?? '', ssl: p0.target?.ssl ?? true,
  })
  const initial = JSON.stringify(form)
  let saved = $state(initial)
  const dirty = $derived(JSON.stringify(form) !== saved)

  let servers = $state<ServerView[]>([])
  let creds = $state<GitCredential[]>([])
  let files = $state<Record<string, string>>({})
  let fileTab = $state('config/deploy.yml')
  let advanced = $state(false)
  let busy = $state(false)
  let err = $state<AppError | null>(null)
  let confirmRemove = $state(false)
  let confirmDelete = $state(false)

  onMount(async () => {
    servers = (await Servers.List()) ?? []
    creds = ((await Projects.GitCredentials()) ?? []).filter(Boolean) as GitCredential[]
    await loadFiles()
  })

  async function loadFiles() {
    if (project.target) files = ((await Projects.PreviewConfig(project.target.id)) ?? {}) as Record<string, string>
  }

  async function save() {
    busy = true
    err = null
    try {
      const p = await Projects.Update(project.id, { ...form, appPort: Number(form.appPort) })
      saved = JSON.stringify(form)
      toasts.push(t('common.savedChanges'))
      onsaved(p!)
      await loadFiles()
    } catch (e) {
      err = toAppError(e)
      if (onField(err, 'healthcheckPath', 'serviceName')) advanced = true
    } finally {
      busy = false
    }
  }

  // Inline checks mirror the backend so a bad value is visible before saving.
  const issues = $derived({
    name: v.text(form.name, 64),
    appPort: v.port(form.appPort),
    domain: v.domain(form.domain),
    healthcheckPath: v.healthPath(form.healthcheckPath),
    serviceName: v.serviceName(form.serviceName),
    gitBranch: project.sourceType === 'git' ? v.branch(form.gitBranch) : null,
    image: project.sourceType === 'image' ? v.image(form.image) : null,
  })
  const valid = $derived(Object.values(issues).every((i) => !i) && (form.dockerfileMode === 'existing' || !!form.framework))
  // A field shows its problem only once it differs from what was loaded, or after a failed save.
  const initialForm = JSON.parse(initial) as Record<string, unknown>
  const msg = (f: keyof typeof issues) =>
    (form[f] !== initialForm[f] ? issueMsg(f, issues[f]) : '') || fieldError(err, f)
  const cardErr = $derived(err && !onField(err, 'name', 'appPort', 'domain', 'healthcheckPath', 'serviceName', 'gitBranch', 'gitCredRef', 'serverId', 'localPath', 'image', 'framework', 'packageManager') ? err : null)
  const isImage = p0.sourceType === 'image'

  // Over the portal a project can't move to another server once it has one
  // or holds secrets: the new server would receive them.
  const serverLocked = $derived(isPortal && !!(project.target?.serverId || project.target?.secretKeys?.length))

  const serverHost = $derived(servers.find((s) => s.id === form.serverId)?.host ?? '')
  // Behind the server's own web server, HTTPS is that server's job.
  const shared = $derived(!!servers.find((s) => s.id === form.serverId)?.proxyPort)
  const domainHint = $derived(
    !form.domain.trim() ? t('project.noDomainHint')
      : /^[\d.]+$|:/.test(serverHost) ? t('project.domainHintIp', { domain: form.domain.trim(), ip: serverHost })
      : t('project.domainHint'),
  )

  let folderOpen = $state(false)
  function changeFolder(path: string) {
    form.localPath = path
    folderOpen = false
  }

  async function del() {
    await Projects.Delete(project.id)
    confirmDelete = false
    toasts.push(t('project.deleted', { name: project.name }))
    ondeleted()
  }

  const setup = $derived(!!project.target?.setupDone)
  const fileNames = $derived(Object.keys(files).sort())
</script>

<div class="section">
  <div class="section-head"><h2>{t('config.basics')}</h2></div>
  <div class="grid-2">
    <Field label={t('project.name')} id="c-name" error={msg('name')}><input id="c-name" class="input" bind:value={form.name} maxlength="64" aria-invalid={!!msg('name')} /></Field>
    <Field label={t('project.server')} hint={serverLocked ? t('portal.changeOnHost') : ''} id="c-srv" error={fieldError(err, 'serverId')}>
      <select id="c-srv" class="select" bind:value={form.serverId} disabled={serverLocked} aria-invalid={onField(err, 'serverId')}>
        <option value="">{t('projects.noServer')}</option>
        {#each servers as s (s.id)}<option value={s.id}>{s.name} ({s.host})</option>{/each}
      </select>
    </Field>
    <Field label={t('project.domain')} hint={domainHint} id="c-domain" error={msg('domain')}>
      <input id="c-domain" class="input mono" bind:value={form.domain} placeholder="app.example.com" spellcheck="false" autocomplete="off" maxlength="253" aria-invalid={!!msg('domain')} />
    </Field>
    <Field label={t('project.appPort')} hint={t('project.appPortHint')} id="c-port" error={msg('appPort')}>
      <input id="c-port" class="input tnum" type="number" min="1" max="65535" step="1" bind:value={form.appPort} aria-invalid={!!msg('appPort')} />
    </Field>
  </div>
  {#if form.domain && shared}
    <p class="small muted">{t('webBlock.https')}</p>
  {:else if form.domain}
    <label class="check"><input type="checkbox" bind:checked={form.ssl} />{t('project.ssl')}</label>
  {/if}
  {#if shared && project.target?.domain && project.target.serverId === form.serverId}
    <WebServerBlock targetId={project.target.id} domain={project.target.domain} />
  {/if}

  {#if isImage}
    <Field label={t('project.image')} hint={isPortal ? t('portal.tagOnly') : t('addProject.imageHint')} id="c-image" error={msg('image')}>
      <input id="c-image" class="input mono" bind:value={form.image} spellcheck="false" autocomplete="off" aria-invalid={!!msg('image')} />
    </Field>
  {:else if project.sourceType === 'local'}
    <Field label={t('project.folder')} hint={isPortal ? t('portal.changeOnHost') : ''} id="c-folder" error={fieldError(err, 'localPath')}>
      <div class="row"><code class="path selectable">{form.localPath}</code>{#if !isPortal}<button class="btn sm" onclick={() => (folderOpen = true)}>{t('common.change')}</button>{/if}</div>
    </Field>
  {:else}
    <div class="grid-2">
      <Field label={t('addProject.branch')} id="c-branch" error={msg('gitBranch')}><input id="c-branch" class="input mono" bind:value={form.gitBranch} spellcheck="false" aria-invalid={!!msg('gitBranch')} /></Field>
      <Field label={t('addProject.gitCred')} id="c-cred" error={fieldError(err, 'gitCredRef')}>
        <select id="c-cred" class="select" bind:value={form.gitCredRef} aria-invalid={onField(err, 'gitCredRef')}>
          <option value="">{t('addProject.publicRepo')}</option>
          {#each creds as c (c.id)}<option value={c.id}>{c.name}</option>{/each}
        </select>
      </Field>
    </div>
  {/if}

  <button class="disclose" onclick={() => (advanced = !advanced)} aria-expanded={advanced}><Icon name={advanced ? 'chevron-down' : 'chevron'} size={14} />{t('common.advanced')}</button>
  {#if advanced}
    <div class="grid-2">
      <Field label={t('project.healthPath')} hint={t('project.healthPathHint')} id="c-hp" error={msg('healthcheckPath')}><input id="c-hp" class="input mono" bind:value={form.healthcheckPath} spellcheck="false" aria-invalid={!!msg('healthcheckPath')} /></Field>
      <Field label={t('project.serviceName')} hint={setup ? t('project.serviceNameWarn') : t('project.serviceNameHint')} id="c-svc" error={msg('serviceName')}><input id="c-svc" class="input mono" bind:value={form.serviceName} spellcheck="false" maxlength="63" aria-invalid={!!msg('serviceName')} /></Field>
    </div>
    {#if !isImage}
      <Field label={t('project.build')} id="c-df">
        <Segmented label={t('project.build')} bind:value={form.dockerfileMode} options={[{ id: 'generated', label: t('project.useHantraDockerfile') }, { id: 'existing', label: t('project.useOwnDockerfile') }]} />
      </Field>
    {/if}
    {#if form.dockerfileMode === 'generated' && !isImage}
      <div class="grid-2">
        <Field label={t('project.framework')} id="c-fw" error={fieldError(err, 'framework')}>
          <select id="c-fw" class="select" bind:value={form.framework}>
            {#each stackGroups as g (g)}
              <optgroup label={tk('frameworkGroup.' + g)}>
                {#each stacks.filter((x) => x.group === g) as f (f.key)}<option value={f.key}>{tk('framework.' + f.key)}</option>{/each}
              </optgroup>
            {/each}
          </select>
        </Field>
        {#if usesPM(form.framework)}
          <Field label={t('project.packageManager')} id="c-pm" error={fieldError(err, 'packageManager')}>
            <select id="c-pm" class="select" bind:value={form.packageManager}>{#each ['npm', 'pnpm', 'yarn', 'bun'] as m (m)}<option value={m}>{m}</option>{/each}</select>
          </Field>
        {/if}
      </div>
    {/if}
    {#if fileNames.length}
      <div class="files">
        <div class="file-head">
          <span class="small muted">{t('config.generatedFiles')}</span>
          <span class="spacer"></span>
          {#each fileNames as f (f)}
            <button class="chip" aria-pressed={fileTab === f} onclick={() => (fileTab = f)}>{f}</button>
          {/each}
        </div>
        <pre class="selectable">{files[fileTab] ?? ''}</pre>
      </div>
    {/if}
  {/if}

  {#if cardErr}<ErrorCard error={cardErr} compact />{/if}
  <div class="row bar">
    <span class="small muted">{dirty ? t('common.unsaved') : ''}</span>
    <span class="spacer"></span>
    <button class="btn primary" disabled={!dirty || busy || !valid} onclick={save}>{#if busy}<span class="spin"></span>{/if}{t('common.save')}</button>
  </div>
</div>

<div class="section">
  <div class="section-head"><h2>{t('config.operations')}</h2><p>{t('config.operationsText')}</p></div>
  <div class="list ops">
    <div class="op"><div><strong>{t('ops.restart')}</strong><p class="small muted">{t('ops.restartText')}</p></div><button class="btn sm" disabled={!setup} onclick={() => onoperate('restart')}>{t('ops.restart')}</button></div>
    <div class="op"><div><strong>{t('ops.prune')}</strong><p class="small muted">{t('ops.pruneText')}</p></div><button class="btn sm" disabled={!setup} onclick={() => onoperate('prune')}>{t('ops.prune')}</button></div>
    <div class="op"><div><strong>{t('ops.lockRelease')}</strong><p class="small muted">{t('ops.lockReleaseText')}</p></div><button class="btn sm" disabled={!project.target?.serverId} onclick={() => onoperate('lock_release')}>{t('ops.lockRelease')}</button></div>
    <div class="op"><div><strong>{t('ops.remove')}</strong><p class="small muted">{t('ops.removeText')}</p></div><button class="btn sm danger" disabled={!setup} onclick={() => (confirmRemove = true)}>{t('ops.remove')}</button></div>
    <div class="op"><div><strong>{t('project.delete')}</strong><p class="small muted">{t('project.deleteText')}</p></div><button class="btn sm danger" onclick={() => (confirmDelete = true)}>{t('project.delete')}</button></div>
  </div>
</div>

<ConfirmDialog bind:open={confirmRemove} title={t('ops.removeConfirmTitle')} confirmLabel={t('ops.remove')} danger requireText={project.target?.serviceName ?? ''}
  onconfirm={() => { confirmRemove = false; onoperate('remove') }}>
  <p>{t('ops.removeConfirmText')}</p>
</ConfirmDialog>

<ConfirmDialog bind:open={confirmDelete} title={t('project.deleteConfirmTitle', { name: project.name })} confirmLabel={t('project.delete')} danger requireText={project.name} onconfirm={del}>
  <p>{t('project.deleteConfirmText')}</p>
</ConfirmDialog>

{#if !isPortal}
  <Dialog bind:open={folderOpen} title={t('addProject.folder')}>
    {#if folderOpen}<FolderInput id="c-folder" onpick={changeFolder} />{/if}
  </Dialog>
{/if}

<style>
  .disclose { align-self: flex-start; display: inline-flex; align-items: center; gap: 4px; padding: 0; border: 0; background: none; color: var(--muted); font-weight: 500; cursor: pointer; }
  .disclose:hover { color: var(--ink); }
  .path { flex: 1; min-width: 0; padding: 8px 11px; border-radius: var(--r); background: var(--sunken); font-size: 12.5px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .files { border: 1px solid var(--line); border-radius: var(--r-lg); overflow: hidden; }
  .file-head { display: flex; gap: 6px; align-items: center; padding: 8px 10px; background: var(--surface); border-bottom: 1px solid var(--line); }
  .chip { border: 0; background: none; padding: 3px 8px; border-radius: 6px; font-family: var(--mono); font-size: 12px; color: var(--muted); cursor: pointer; }
  .chip:hover { color: var(--ink); }
  .chip[aria-pressed='true'] { color: var(--ink); background: var(--raised); }
  pre { margin: 0; padding: 14px 16px; background: var(--sunken); font-family: var(--mono); font-size: 12.5px; max-height: 360px; overflow: auto; line-height: 1.55; }
  .bar { padding-top: 6px; }
  .op { display: flex; align-items: center; gap: 16px; padding: 14px 16px; }
  .op > div { flex: 1; }
</style>
