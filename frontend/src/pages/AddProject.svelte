<script lang="ts">
  import { onMount } from 'svelte'
  import { Projects, Servers, toAppError, type AppError, type Inspection, type ServerView, type GitCredential } from '../lib/api'
  import { router } from '../lib/stores/router.svelte'
  import { toasts } from '../lib/stores/toasts.svelte'
  import { t, tk } from '../lib/i18n.svelte'
  import Icon from '../lib/components/Icon.svelte'
  import Field from '../lib/components/Field.svelte'
  import Segmented from '../lib/components/Segmented.svelte'
  import ErrorCard from '../lib/components/ErrorCard.svelte'
  import GitAccess from '../lib/components/GitAccess.svelte'
  import FolderInput from '../lib/components/FolderInput.svelte'
  import { fieldError, issueMsg, onField } from '../lib/forms'
  import { stacks, stackGroups, usesPM, isStack } from '../lib/stacks'
  import { isPortal } from '../lib/portal.svelte'
  import * as v from '../lib/validate'
  import { cleanRepoUrl } from '../lib/gitref'

  type Step = 'source' | 'review' | 'destination'
  let step = $state<Step>('source')
  // The portal can't reach folders on the host, so it starts at git.
  let kind = $state(isPortal ? 'git' : 'local')
  let folder = $state('')
  let gitUrl = $state('')
  let image = $state('')
  let imageTouched = $state(false)
  let gitCred = $state('')
  let branches = $state<string[]>([])
  let branch = $state('')
  let creds = $state<GitCredential[]>([])
  let servers = $state<ServerView[]>([])
  let busy = $state(false)
  let err = $state<AppError | null>(null)
  let ins = $state<Inspection | null>(null)

  // Editable result
  let name = $state('')
  let framework = $state('')
  let pm = $state('npm')
  let port = $state(3000)
  let health = $state('/')
  let dockerfileMode = $state('generated')
  let advanced = $state(false)
  let serverId = $state('')
  let domain = $state('')
  let importKamal = $state(true)
  let urlBranch = ''

  let gitAccess: GitAccess | undefined = $state()
  let trusting = $state(false)
  let retry: (() => Promise<void>) | null = null

  // Host of the repo URL as the backend keys credentials: host, or host:port.
  function repoHost(u: string): string {
    const s = u.trim()
    const scp = s.match(/^[\w.-]+@([^:/\s]+):/)
    if (scp && !s.includes('://')) return scp[1].toLowerCase()
    try {
      const url = new URL(s)
      const def = url.protocol === 'https:' ? '443' : url.protocol === 'http:' ? '80' : '22'
      return (url.port && url.port !== def ? `${url.hostname}:${url.port}` : url.hostname).toLowerCase()
    } catch {
      return ''
    }
  }
  const host = $derived(repoHost(gitUrl))
  const isSSH = $derived(/^ssh:\/\//i.test(gitUrl.trim()) || (/^[\w.-]+@[^:/\s]+:/.test(gitUrl.trim()) && !gitUrl.includes('://')))
  const urlHasSecret = $derived(/^https?:\/\/[^/@\s]*:[^/@\s]*@/i.test(gitUrl.trim()) || /^https?:\/\/(ghp_|github_pat_|glpat-)/i.test(gitUrl.trim()))
  // Only credentials that can work for this URL are offered.
  const usable = $derived(creds.filter((c) => (isSSH ? c.kind === 'ssh_key' : c.kind === 'token' && (!host || c.host === host))))
  $effect(() => {
    if (gitCred && !usable.some((c) => c.id === gitCred)) gitCred = ''
    if (!gitCred && host && usable.length === 1) gitCred = usable[0].id
  })
  $effect(() => {
    // A different URL means different branches.
    void gitUrl
    branches = []
    branch = urlBranch
    urlBranch = ''
  })

  // A browser link, "git clone …" or an address without https:// becomes
  // a clean URL; a branch in the link is kept.
  function tidyUrl() {
    const r = cleanRepoUrl(gitUrl)
    if (r.url && r.url !== gitUrl) {
      urlBranch = r.branch
      gitUrl = r.url
    } else if (r.branch) branch = r.branch
    autoBranches()
  }

  // Branches load on their own once the address looks complete. A private
  // repo without access fails quietly here; Continue shows the real error.
  let branchesFor = ''
  async function autoBranches() {
    const url = gitUrl.trim()
    if (!url || urlHasSecret || branchesFor === url + gitCred || busy) return
    if (!/^(https?:\/\/[^/]+\/.+\/.+|ssh:\/\/.+|[\w.-]+@[^:/\s]+:.+)/.test(url)) return
    branchesFor = url + gitCred
    try {
      const list = (await Projects.GitBranches(url, gitCred)) ?? []
      if (gitUrl.trim() !== url) return
      branches = list
      if (!branch || !list.includes(branch)) branch = list[0] ?? branch
    } catch {
      branchesFor = ''
    }
  }

  async function attempt(fn: () => Promise<void>) {
    err = null
    busy = true
    retry = fn
    try {
      await fn()
      retry = null
    } catch (e) {
      err = toAppError(e)
    } finally {
      busy = false
    }
  }

  async function trustHost() {
    if (!err) return
    trusting = true
    try {
      await Projects.TrustGitHost(err.params.host ?? '', err.params.key ?? '')
      const again = retry
      err = null
      if (again) await attempt(again)
    } catch (e) {
      err = toAppError(e)
    } finally {
      trusting = false
    }
  }

  const pms = ['npm', 'pnpm', 'yarn', 'bun']

  onMount(async () => {
    creds = ((await Projects.GitCredentials()) ?? []).filter(Boolean) as GitCredential[]
    servers = (await Servers.List()) ?? []
    pickServer()
  })

  // The server named in an existing Kamal config wins, then a ready one.
  function pickServer() {
    const hosts = ins?.existing?.hosts ?? []
    serverId = servers.find((s) => hosts.includes(s.host))?.id ?? servers.find((s) => s.keyInstalled)?.id ?? servers[0]?.id ?? ''
  }

  const imageIssue = $derived(v.image(image))
  // ghcr.io/team/shop-api:1.2 becomes "shop-api".
  function imageName(ref: string) {
    const path = ref.trim().split('@')[0]
    const last = path.slice(path.lastIndexOf('/') + 1)
    return last.split(':')[0] || 'app'
  }

  function useImage() {
    imageTouched = true
    if (imageIssue) return
    err = null
    ins = null
    name = imageName(image)
    framework = 'image'
    pm = ''
    port = 80
    health = '/'
    dockerfileMode = 'generated'
    step = 'review'
  }

  async function pick(p: string) {
    folder = p
    await inspect()
  }

  function listBranches() {
    return attempt(async () => {
      branches = (await Projects.GitBranches(gitUrl, gitCred)) ?? []
      branch = branches[0] ?? ''
    })
  }

  function inspect() {
    return attempt(doInspect)
  }

  async function doInspect() {
    {
      ins = kind === 'local' ? await Projects.InspectFolder(folder) : await Projects.InspectGit(gitUrl, branch, gitCred)
      const d = ins!.detect!
      name = d.name
      framework = isStack(d.stack) ? d.stack : ''
      pm = d.packageManager || 'npm'
      port = d.appPort
      health = d.healthPath || '/'
      dockerfileMode = d.hasDockerfile ? 'existing' : 'generated'
      if (ins!.existing) {
        if (ins!.existing.appPort) port = ins!.existing.appPort
        if (ins!.existing.domain) domain = ins!.existing.domain
        if (ins!.existing.healthPath) health = ins!.existing.healthPath
        importKamal = true
        pickServer()
      }
      step = 'review'
    }
  }

  async function create() {
    err = null
    busy = true
    try {
      const p = await Projects.Create({
        name, sourceType: kind, localPath: folder, pendingId: ins?.pendingId ?? '', gitUrl, gitBranch: branch, gitCredRef: gitCred, image: kind === 'image' ? image.trim() : '',
        framework: dockerfileMode === 'existing' ? 'dockerfile' : framework, packageManager: pm, appPort: Number(port),
        healthcheckPath: health, dockerfileMode, serverId, domain,
        importKamal: !!ins?.existing && importKamal,
      })
      toasts.push(t('addProject.created', { name }))
      router.go({ name: 'project', id: p!.id })
    } catch (e) {
      err = toAppError(e)
      if (onField(err, 'name', 'appPort', 'healthcheckPath', 'framework', 'packageManager', 'dockerfileMode')) step = 'review'
      else if (onField(err, 'localPath', 'gitUrl', 'gitBranch', 'gitCredRef', 'image')) step = 'source'
    } finally {
      busy = false
    }
  }

  const detected = $derived(ins?.detect)
  const summary = $derived.by(() => {
    if (!detected) return ''
    const parts = [tk('framework.' + detected.framework, {}, detected.framework)]
    if (detected.packageManager && usesPM(detected.stack)) parts.push(detected.packageManager)
    parts.push(t('addProject.portN', { port: detected.appPort }))
    return parts.join(', ')
  })
  const serverHost = $derived(servers.find((s) => s.id === serverId)?.host ?? '')
  const domainHint = $derived(
    !domain.trim() ? t('project.noDomainHint')
      : /^[\d.]+$|:/.test(serverHost) ? t('project.domainHintIp', { domain: domain.trim(), ip: serverHost })
      : t('project.domainHint'),
  )
  const portBad = $derived(!Number.isInteger(Number(port)) || Number(port) < 1 || Number(port) > 65535)
  const canReview = $derived(name.trim() && !portBad && (dockerfileMode === 'existing' || framework))
  const sourceOptions = [
    ...(isPortal ? [] : [{ id: 'local', label: t('addProject.local') }]),
    { id: 'git', label: t('addProject.git') },
    { id: 'image', label: t('addProject.image') },
  ]
</script>

<div class="page narrow">
  <button class="back" onclick={() => router.back({ name: 'projects' })}><Icon name="back" size={16} />{t('nav.projects')}</button>
  <header class="page-head">
    <div class="titles">
      <h1>{t('addProject.title')}</h1>
      <p>{t('addProject.subtitle')}</p>
    </div>
  </header>

  <ol class="wizard" aria-label={t('addProject.title')}>
    {#each ['source', 'review', 'destination'] as s, i (s)}
      <li class:current={step === s} class:done={['source', 'review', 'destination'].indexOf(step) > i}>{tk('addProject.step.' + s)}</li>
    {/each}
  </ol>

  {#if step === 'source'}
    <div class="section">
      <Segmented label={t('addProject.sourceLabel')} bind:value={kind} options={sourceOptions} />
      {#if kind === 'local'}
        <Field label={t('addProject.folder')} hint={t('addProject.chooseFolderText')} id="folder">
          <FolderInput id="folder" {busy} error={fieldError(err, 'localPath')} onpick={pick} />
        </Field>
      {:else if kind === 'image'}
        <Field label={t('addProject.imageRef')} hint={t('addProject.imageHint')} id="image"
          error={(imageTouched && image ? issueMsg('image', imageIssue) : '') || fieldError(err, 'image')}>
          <input id="image" class="input mono" bind:value={image} placeholder="ghcr.io/team/app:1.4.2" spellcheck="false" autocomplete="off"
            onblur={() => (imageTouched = true)} onkeydown={(e) => e.key === 'Enter' && useImage()}
            aria-invalid={(imageTouched && !!image && !!imageIssue) || onField(err, 'image')} />
        </Field>
        <div class="row">
          <span class="spacer"></span>
          <button class="btn primary" onclick={useImage} disabled={!image.trim()}>{t('common.continue')}</button>
        </div>
      {:else}
        <Field label={t('addProject.gitUrl')} hint={t('addProject.gitUrlHint')} id="git-url"
          error={urlHasSecret ? t('invalid.credentialsInUrl', { field: t('field.gitUrl') }) : fieldError(err, 'gitUrl')}>
          <input id="git-url" class="input mono" bind:value={gitUrl} placeholder="https://github.com/team/app.git" spellcheck="false" autocomplete="off"
            onblur={tidyUrl} onpaste={() => setTimeout(tidyUrl)} onkeydown={(e) => e.key === 'Enter' && (tidyUrl(), inspect())}
            aria-invalid={urlHasSecret || onField(err, 'gitUrl')} />
        </Field>
        <div class="grid-2">
          <Field label={t('addProject.gitCred')} hint={isSSH && !usable.length ? t('addProject.sshNeedsKey') : t('addProject.gitCredHint')} id="git-cred" error={fieldError(err, 'gitCredRef')}>
            <select id="git-cred" class="select" bind:value={gitCred} aria-invalid={onField(err, 'gitCredRef')}>
              <option value="">{isSSH ? t('addProject.chooseKey') : t('addProject.publicRepo')}</option>
              {#each usable as c (c.id)}<option value={c.id}>{c.name}{c.host ? ` (${c.host})` : ''}</option>{/each}
            </select>
          </Field>
          <Field label={t('addProject.branch')} id="git-branch" error={fieldError(err, 'gitBranch')}>
            {#if branches.length}
              <select id="git-branch" class="select" bind:value={branch}>
                {#each branches as b (b)}<option value={b}>{b}</option>{/each}
              </select>
            {:else}
              <div class="row">
                <input id="git-branch" class="input mono" bind:value={branch} placeholder={t('addProject.defaultBranch')} spellcheck="false" autocomplete="off" />
                <button class="btn icon" onclick={listBranches} disabled={!gitUrl || busy} title={t('addProject.loadBranches')} aria-label={t('addProject.loadBranches')}><Icon name="refresh" size={15} /></button>
              </div>
            {/if}
          </Field>
        </div>
        <div class="row">
          <button class="btn ghost sm" onclick={() => gitAccess?.add()}><Icon name="plus" size={13} />{t('git.add')}</button>
          <span class="spacer"></span>
          <button class="btn primary" onclick={inspect} disabled={!gitUrl.trim() || urlHasSecret || busy}>{#if busy}<span class="spin"></span>{/if}{t('addProject.cloneInspect')}</button>
        </div>
      {/if}
      {#if err?.code === 'HOST_KEY_UNKNOWN'}
        <div class="trust">
          <div class="row"><Icon name="fingerprint" size={18} /><strong>{t('git.trustTitle', { host: err.params.host ?? '' })}</strong></div>
          <p class="small muted">{t('git.trustText')}</p>
          <code class="fp selectable">{err.params.fingerprint}</code>
          <div class="row"><span class="spacer"></span>
            <button class="btn" onclick={() => (err = null)}>{t('common.cancel')}</button>
            <button class="btn primary" onclick={trustHost} disabled={trusting}>{#if trusting}<span class="spin"></span>{/if}{t('git.trustAction')}</button>
          </div>
        </div>
      {:else if err && !onField(err, 'gitUrl', 'gitBranch', 'gitCredRef', 'localPath', 'image')}<ErrorCard error={err} />{/if}
    </div>

  {:else if step === 'review'}
    <div class="section">
      {#if err && onField(err, 'framework', 'packageManager', 'dockerfileMode')}<ErrorCard error={err} compact />{/if}
      {#if kind === 'image'}
        <div class="detected">
          <Icon name="box" size={18} />
          <span class="mono">{image.trim()}</span>
        </div>
      {:else if detected?.framework === 'unknown'}
        <div class="note warn"><Icon name="alert" size={16} /><div><strong>{t('addProject.unknownTitle')}</strong><br />{t('addProject.unknownText')}</div></div>
      {:else}
        <div class="detected">
          <Icon name="check" size={18} stroke={2} />
          <span>{t('addProject.detected', { summary })}</span>
        </div>
      {/if}
      {#if dockerfileMode === 'generated' && kind !== 'image'}
        {#each detected?.notes ?? [] as n (n)}
          <div class="note"><Icon name="info" size={16} /><span>{tk('detectNote.' + n)}</span></div>
        {/each}
      {/if}
      <Field label={t('project.name')} id="p-name" error={fieldError(err, 'name')}><input id="p-name" class="input" bind:value={name} maxlength="64" aria-invalid={onField(err, 'name')} /></Field>

      {#if detected?.hasDockerfile}
        <Field label={t('project.build')} id="df">
          <Segmented label={t('project.build')} bind:value={dockerfileMode} options={[{ id: 'existing', label: t('project.useOwnDockerfile') }, { id: 'generated', label: t('project.useHantraDockerfile') }]} />
        </Field>
      {/if}
      {#if dockerfileMode === 'generated' && kind !== 'image'}
        <div class="grid-2">
          <Field label={t('project.framework')} id="fw">
            <select id="fw" class="select" bind:value={framework}>
              <option value="" disabled>{t('addProject.chooseTemplate')}</option>
              {#each stackGroups as g (g)}
                <optgroup label={tk('frameworkGroup.' + g)}>
                  {#each stacks.filter((x) => x.group === g) as f (f.key)}<option value={f.key}>{tk('framework.' + f.key)}</option>{/each}
                </optgroup>
              {/each}
            </select>
          </Field>
          {#if usesPM(framework)}
            <Field label={t('project.packageManager')} id="pm">
              <select id="pm" class="select" bind:value={pm}>{#each pms as m (m)}<option value={m}>{m}</option>{/each}</select>
            </Field>
          {/if}
        </div>
        {#if framework === 'nextjs' && detected && !detected.nextStandalone}
          <div class="note"><Icon name="info" size={16} /><span>{t('addProject.standaloneTip')}</span></div>
        {/if}
      {/if}
      <div class="grid-2">
        <Field label={t('project.appPort')} hint={t(kind === 'image' ? 'addProject.imagePortHint' : 'project.appPortHint')} id="port" error={portBad ? t('invalid.range', { field: t('field.appPort'), min: 1, max: 65535 }) : fieldError(err, 'appPort')}><input id="port" class="input tnum" type="number" min="1" max="65535" step="1" bind:value={port} aria-invalid={portBad} /></Field>
      </div>
      <button class="disclose" onclick={() => (advanced = !advanced)} aria-expanded={advanced}><Icon name={advanced ? 'chevron-down' : 'chevron'} size={14} />{t('common.advanced')}</button>
      {#if advanced}
        <div class="grid-2">
          <Field label={t('project.healthPath')} hint={t('project.healthPathHint')} id="hp" error={fieldError(err, 'healthcheckPath')}><input id="hp" class="input mono" bind:value={health} aria-invalid={onField(err, 'healthcheckPath')} /></Field>
        </div>
      {/if}
      {#if ins?.existing}
        {@const ex = ins.existing}
        {@const envN = Object.keys(ex.envClear ?? {}).length}
        {@const secN = (ex.secretKeys ?? []).length}
        {@const missing = (ex.secretKeys ?? []).filter((k) => !(ex.found ?? []).includes(k))}
        <div class="kamal">
          <label class="check"><input type="checkbox" bind:checked={importKamal} /><span><strong>{t('addProject.useKamal')}</strong></span></label>
          {#if importKamal}
            <p class="small muted">{t('addProject.useKamalText', { env: envN, secrets: secN })}</p>
            {#if missing.length}<p class="small warn-text">{t('addProject.useKamalMissing', { names: missing.join(', ') })}</p>{/if}
          {/if}
          <p class="small muted">{t('addProject.existingConfig')}</p>
        </div>
      {/if}
      <div class="row foot">
        <button class="btn" onclick={() => (step = 'source')}>{t('common.back')}</button>
        <span class="spacer"></span>
        <button class="btn primary" disabled={!canReview} onclick={() => (step = 'destination')}>{t('common.continue')}</button>
      </div>
    </div>

  {:else}
    <div class="section">
      {#if !servers.length}
        <div class="note"><Icon name="server" size={16} /><span>{t('addProject.noServers')}</span></div>
        <div><button class="btn" onclick={() => router.go({ name: 'server-new' })}><Icon name="plus" size={15} />{t('servers.add')}</button></div>
      {:else}
        <Field label={t('project.server')} id="srv">
          <select id="srv" class="select" bind:value={serverId}>
            {#each servers as s (s.id)}<option value={s.id}>{s.name} ({s.host})</option>{/each}
          </select>
        </Field>
      {/if}
      <Field label={t('project.domain')} hint={domainHint} id="domain" error={fieldError(err, 'domain')}>
        <input id="domain" class="input mono" bind:value={domain} placeholder="app.example.com" spellcheck="false" autocomplete="off" aria-invalid={onField(err, 'domain')} />
      </Field>
      {#if err && !onField(err, 'domain')}<ErrorCard error={err} />{/if}
      <div class="row foot">
        <button class="btn" onclick={() => (step = 'review')}>{t('common.back')}</button>
        <span class="spacer"></span>
        <button class="btn primary" onclick={create} disabled={busy}>{#if busy}<span class="spin"></span>{/if}{t('addProject.create')}</button>
      </div>
    </div>
  {/if}
</div>

<GitAccess bind:this={gitAccess} headless onchange={(l) => (creds = l)} />

<style>
  .narrow { max-width: 760px; }
  .trust { display: flex; flex-direction: column; gap: 10px; padding: 16px; border-radius: var(--r-lg); border: 1px solid var(--line); background: var(--surface); }
  .fp { padding: 10px 12px; border-radius: var(--r); background: var(--sunken); font-size: 12.5px; word-break: break-all; }
  .detected { display: flex; gap: 10px; align-items: center; padding: 14px 16px; border-radius: var(--r-lg); background: var(--ok-soft); font-weight: 500; }
  .detected :global(svg) { color: var(--ok); }
  .disclose { align-self: flex-start; display: inline-flex; align-items: center; gap: 4px; padding: 0; border: 0; background: none; color: var(--muted); font-weight: 500; cursor: pointer; }
  .disclose:hover { color: var(--ink); }
  .foot { margin-top: 10px; }
  .kamal { display: flex; flex-direction: column; gap: 6px; padding: 14px 16px; border-radius: var(--r-lg); border: 1px solid var(--line); }
  .warn-text { color: var(--warn); }
  .btn.icon { width: 38px; padding: 0; justify-content: center; flex: none; }
</style>
