<script lang="ts">
  import { onMount } from 'svelte'
  import { Servers, Deploys, toAppError, type AppError, type Server, type ServerApp, type HostKeyInfo } from '../lib/api'
  import { router } from '../lib/stores/router.svelte'
  import { runs } from '../lib/stores/runs.svelte'
  import { toasts } from '../lib/stores/toasts.svelte'
  import { t, fmtRelative } from '../lib/i18n.svelte'
  import Icon from '../lib/components/Icon.svelte'
  import Avatar from '../lib/components/Avatar.svelte'
  import ServerFacts from '../lib/components/ServerFacts.svelte'
  import ErrorCard from '../lib/components/ErrorCard.svelte'
  import CopyField from '../lib/components/CopyField.svelte'
  import Dialog from '../lib/components/Dialog.svelte'
  import ConfirmDialog from '../lib/components/ConfirmDialog.svelte'
  import Field from '../lib/components/Field.svelte'
  import SecretInput from '../lib/components/SecretInput.svelte'

  let { id }: { id: string } = $props()

  let server = $state<Server | null>(null)
  let apps = $state<ServerApp[]>([])
  let err = $state<AppError | null>(null)
  let testing = $state(false)
  let editOpen = $state(false)
  let edit = $state({ name: '', host: '', port: 22, user: '' })
  let deleteOpen = $state(false)
  let revoke = $state(true)
  let installOpen = $state(false)
  let installErr = $state<AppError | null>(null)
  let password = $state('')
  let command = $state('')
  let scanned = $state<HostKeyInfo | null>(null)
  let busy = $state(false)

  async function load() {
    server = await Servers.Get(id)
    apps = (await Servers.Apps(id)) ?? []
    command = (await Servers.InstallCommand(id)) ?? ''
  }
  onMount(load)

  async function test() {
    testing = true
    err = null
    try {
      server = await Servers.Test(id)
      toasts.push(t('servers.testOk'))
    } catch (e) {
      err = toAppError(e)
    } finally {
      testing = false
    }
  }

  async function trustNew(key: string) {
    server = await Servers.TrustHostKey(id, key)
    scanned = null
    err = null
    await test()
  }

  async function scan() {
    err = null
    try {
      scanned = await Servers.ScanHostKey(server!.host, server!.port)
    } catch (e) {
      err = toAppError(e)
    }
  }

  async function saveEdit() {
    busy = true
    try {
      server = await Servers.Update(id, { ...edit, port: Number(edit.port) })
      editOpen = false
      toasts.push(t('common.savedChanges'))
    } catch (e) {
      err = toAppError(e)
      editOpen = false
    } finally {
      busy = false
    }
  }

  async function install() {
    busy = true
    err = null
    installErr = null
    try {
      server = await Servers.InstallKey(id, password)
      password = ''
      installOpen = false
      toasts.push(t('servers.testOk'))
    } catch (e) {
      const ae = toAppError(e)
      // A mistyped password is fixed right in the dialog.
      if (ae.code === 'SSH_PASSWORD_REJECTED') installErr = ae
      else {
        err = ae
        installOpen = false
      }
    } finally {
      busy = false
    }
  }

  async function del() {
    busy = true
    try {
      await Servers.Delete(id, revoke)
      deleteOpen = false
      toasts.push(t('servers.deleted', { name: server?.name ?? '' }))
      router.go({ name: 'servers' })
    } catch (e) {
      deleteOpen = false
      err = toAppError(e)
    } finally {
      busy = false
    }
  }

  async function pruneAll() {
    let started = 0
    for (const a of apps) {
      if (!a.version) continue
      try {
        const runId = await Deploys.Operate(a.targetId, 'prune')
        await runs.track(runId)
        started++
      } catch (e) {
        err = toAppError(e)
      }
    }
    if (started) toasts.push(t('servers.pruneStarted', { n: started }), 'info')
  }
</script>

<div class="page">
  <button class="back" onclick={() => router.go({ name: 'servers' })}><Icon name="back" size={16} />{t('nav.servers')}</button>
  {#if server}
    <header class="page-head">
      <Avatar name={server.name} size={40} />
      <div class="titles">
        <h1>{server.name}</h1>
        <p class="mono small">{server.user}@{server.host}{server.port !== 22 ? `:${server.port}` : ''}</p>
      </div>
      <button class="btn" onclick={() => { edit = { name: server!.name, host: server!.host, port: server!.port, user: server!.user }; editOpen = true }}>{t('common.edit')}</button>
      <button class="btn primary" onclick={test} disabled={testing || !server.hostFingerprint}>{#if testing}<span class="spin"></span>{:else}<Icon name="refresh" size={15} />{/if}{t('servers.retest')}</button>
    </header>

    {#if err}
      <div class="err">
        <ErrorCard error={err}>
          {#snippet actions()}
            {#if err?.code === 'HOST_KEY_CHANGED' && err.params.key}
              <button class="btn sm danger" onclick={() => trustNew(err?.params.key ?? '')}>{t('servers.trustNew')}</button>
            {/if}
            {#if err?.code === 'SSH_AUTH_FAILED'}<button class="btn sm" onclick={() => (installOpen = true)}>{t('servers.reinstallKey')}</button>{/if}
          {/snippet}
        </ErrorCard>
      </div>
    {/if}

    {#if !server.hostFingerprint}
      <div class="section">
        <div class="note warn"><Icon name="fingerprint" size={16} /><span>{t('servers.identityMissing')}</span></div>
        {#if scanned}
          <code class="fp selectable">{scanned.fingerprint}</code>
          <div><button class="btn primary sm" onclick={() => trustNew(scanned!.key)}>{t('addServer.trust')}</button></div>
        {:else}
          <div><button class="btn sm" onclick={scan}>{t('servers.checkIdentity')}</button></div>
        {/if}
      </div>
    {:else if !server.keyInstalled}
      <div class="section">
        <div class="note warn"><Icon name="key" size={16} /><span>{t('servers.keyNotInstalled')}</span></div>
        <div class="row"><button class="btn primary sm" onclick={() => (installOpen = true)}>{t('addServer.installKey')}</button></div>
        <CopyField value={command} wrap />
      </div>
    {/if}

    <div class="section">
      <div class="section-head"><h2>{t('server.specs')}</h2>{#if server.lastCheckedAt}<p>{t('servers.checked', { when: fmtRelative(server.lastCheckedAt) })}</p>{/if}</div>
      <ServerFacts {server} />
    </div>

    <div class="section">
      <div class="section-head"><h2>{t('server.apps')}</h2><span class="spacer"></span>
        {#if apps.some((a) => a.version)}<button class="btn sm" onclick={pruneAll}><Icon name="broom" size={14} />{t('ops.prune')}</button>{/if}
      </div>
      {#if apps.length}
        <div class="list">
          {#each apps as a (a.targetId)}
            <button class="app" onclick={() => router.go({ name: 'project', id: a.projectId })}>
              <strong>{a.projectName}</strong>
              <span class="mono small muted">{a.domain || server.host}</span>
              <span class="spacer"></span>
              {#if a.version}<span class="mono small">{a.version}</span>{:else}<span class="small muted">{t('projects.neverDeployed')}</span>{/if}
              <Icon name="chevron" size={15} />
            </button>
          {/each}
        </div>
      {:else}
        <p class="muted">{t('server.noApps')}</p>
      {/if}
    </div>

    <div class="section">
      <div class="section-head"><h2>{t('server.access')}</h2></div>
      <dl class="kv-grid">
        <dt>{t('server.accessKey')}</dt>
        <dd class="stack gap"><CopyField value={server.publicKey} /><span class="small muted">{t('server.accessKeyHint')}</span></dd>
        <dt>{t('server.identity')}</dt>
        <dd><code class="selectable">{server.hostFingerprint || t('common.none')}</code></dd>
      </dl>
    </div>

    <div class="section">
      <div class="list danger-zone">
        <div class="op">
          <div><strong>{t('servers.delete')}</strong><p class="small muted">{t('servers.deleteText')}</p></div>
          <button class="btn sm danger" onclick={() => (deleteOpen = true)}>{t('servers.delete')}</button>
        </div>
      </div>
    </div>
  {/if}
</div>

<Dialog bind:open={editOpen} title={t('servers.editTitle')}>
  <div class="grid-2">
    <Field label={t('addServer.name')} id="e-name"><input id="e-name" class="input" bind:value={edit.name} /></Field>
    <Field label={t('addServer.host')} id="e-host"><input id="e-host" class="input mono" bind:value={edit.host} /></Field>
    <Field label={t('addServer.user')} id="e-user"><input id="e-user" class="input mono" bind:value={edit.user} /></Field>
    <Field label={t('addServer.port')} id="e-port"><input id="e-port" class="input" type="number" bind:value={edit.port} /></Field>
  </div>
  {#if server && (edit.host !== server.host || Number(edit.port) !== server.port)}
    <div class="note warn"><Icon name="fingerprint" size={16} /><span>{t('servers.hostChangeWarn')}</span></div>
  {/if}
  {#snippet actions()}
    <button class="btn" onclick={() => (editOpen = false)}>{t('common.cancel')}</button>
    <button class="btn primary" onclick={saveEdit} disabled={busy}>{t('common.save')}</button>
  {/snippet}
</Dialog>

<Dialog bind:open={installOpen} title={t('servers.reinstallKey')}>
  <Field label={t('addServer.password', { user: server?.user ?? 'root' })} hint={t('addServer.passwordHint')} id="i-pw"><SecretInput id="i-pw" bind:value={password} onenter={install} /></Field>
  {#if installErr}<ErrorCard error={installErr} compact />{/if}
  {#snippet actions()}
    <button class="btn" onclick={() => (installOpen = false)}>{t('common.cancel')}</button>
    <button class="btn primary" onclick={install} disabled={!password || busy}>{t('addServer.installKey')}</button>
  {/snippet}
</Dialog>

<ConfirmDialog bind:open={deleteOpen} title={t('servers.deleteConfirm', { name: server?.name ?? '' })} confirmLabel={t('servers.delete')} danger requireText={server?.name ?? ''} {busy} onconfirm={del}>
  <p>{t('servers.deleteConfirmText')}</p>
  {#if server?.keyInstalled}
    <label class="check"><input type="checkbox" bind:checked={revoke} />{t('servers.revokeKey')}</label>
  {/if}
</ConfirmDialog>

<style>
  .err { margin-bottom: 24px; }
  .fp { font-size: 13px; padding: 10px 12px; border-radius: var(--r); background: var(--sunken); word-break: break-all; }
  .app { width: 100%; display: flex; align-items: center; gap: 14px; padding: 13px 16px; border: 0; background: var(--surface); text-align: left; cursor: pointer; color: var(--ink); }
  .app:hover { background: var(--hover); }
  .app :global(svg) { color: var(--muted); }
  .gap { gap: 6px; }
  .op { display: flex; align-items: center; gap: 16px; padding: 14px 16px; }
  .op > div { flex: 1; }
</style>
