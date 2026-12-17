<script lang="ts" module>
  export type Provider = 'github' | 'gitlab' | 'bitbucket' | 'azure' | 'gitea' | 'other'
  export const PROVIDERS: { id: Provider; host: string; user: string }[] = [
    { id: 'github', host: 'github.com', user: 'x-access-token' },
    { id: 'gitlab', host: 'gitlab.com', user: 'oauth2' },
    { id: 'bitbucket', host: 'bitbucket.org', user: 'x-token-auth' },
    { id: 'azure', host: 'dev.azure.com', user: 'pat' },
    { id: 'gitea', host: 'codeberg.org', user: '' },
    { id: 'other', host: '', user: '' },
  ]
</script>

<script lang="ts">
  import { isPortal, chooseFile } from '../portal.svelte'
  import { onMount } from 'svelte'
  import { Projects, System, toAppError, type AppError, type GitCredential } from '../api'
  import { t, tk, fmtRelative } from '../i18n.svelte'
  import { toasts } from '../stores/toasts.svelte'
  import { fieldError, onField } from '../forms'
  import Icon from './Icon.svelte'
  import Dialog from './Dialog.svelte'
  import ConfirmDialog from './ConfirmDialog.svelte'
  import Field from './Field.svelte'
  import SecretInput from './SecretInput.svelte'
  import CopyField from './CopyField.svelte'
  import ErrorCard from './ErrorCard.svelte'
  import Segmented from './Segmented.svelte'

  let { onchange, headless = false }: { onchange?: (list: GitCredential[]) => void; headless?: boolean } = $props()

  let creds = $state<GitCredential[] | null>(null)
  let open = $state(false)
  let removing = $state<GitCredential | null>(null)
  let created = $state<GitCredential | null>(null)
  let err = $state<AppError | null>(null)
  let busy = $state(false)
  let showAdvanced = $state(false)

  let provider = $state<Provider>('github')
  let hosting = $state<'cloud' | 'self'>('cloud')
  let method = $state<'token' | 'key'>('token')
  let keySource = $state<'generate' | 'import'>('generate')
  let form = $state({ name: '', host: 'github.com', username: 'x-access-token', token: '', caCert: '', keyPath: '', keyPassphrase: '' })

  const preset = $derived(PROVIDERS.find((p) => p.id === provider)!)
  const selfHosted = $derived(hosting === 'self' || provider === 'other')
  const needsUser = $derived(provider === 'gitea' || provider === 'other' || (provider === 'bitbucket' && hosting === 'self'))
  const canSave = $derived(
    !busy && form.name.trim() !== '' && form.host.trim() !== '' &&
      (method === 'token' ? form.token.trim().length > 0 : keySource === 'generate' || form.keyPath !== ''),
  )

  async function load() {
    creds = ((await Projects.GitCredentials()) ?? []).filter(Boolean) as GitCredential[]
    onchange?.(creds)
  }
  onMount(load)

  export function add() {
    err = null
    created = null
    provider = 'github'
    hosting = 'cloud'
    method = 'token'
    keySource = 'generate'
    showAdvanced = false
    form = { name: '', host: 'github.com', username: 'x-access-token', token: '', caCert: '', keyPath: '', keyPassphrase: '' }
    keyData = ''
    open = true
  }

  function pick(p: Provider) {
    provider = p
    const pr = PROVIDERS.find((x) => x.id === p)!
    if (p === 'other') hosting = 'self'
    if (hosting === 'cloud' || !form.host) form.host = pr.host
    form.username = pr.user
  }

  function setHosting(h: string) {
    hosting = h as 'cloud' | 'self'
    form.host = hosting === 'cloud' ? preset.host : ''
  }

  let keyData = ''
  async function pickKey() {
    if (isPortal) {
      try {
        const f = await chooseFile(64 * 1024)
        if (f) {
          form.keyPath = f.name
          keyData = f.text
        }
      } catch (e) {
        err = toAppError(e)
      }
      return
    }
    const p = await System.PickFile(t('addServer.pickKey'))
    if (p) form.keyPath = p
  }

  async function save() {
    busy = true
    err = null
    try {
      if (method === 'token') {
        await Projects.CreateGitToken({ name: form.name, provider, host: form.host, username: form.username, token: form.token, caCert: form.caCert })
        open = false
        toasts.push(t('git.saved'))
      } else {
        created = await Projects.CreateGitKey({ name: form.name, provider, host: form.host, keyPath: keySource === 'import' && !isPortal ? form.keyPath : '', keyData: keySource === 'import' ? keyData : '', keyPassphrase: form.keyPassphrase })
        if (keySource === 'import') {
          open = false
          toasts.push(t('git.saved'))
        }
      }
      form.token = ''
      form.keyPassphrase = ''
      await load()
    } catch (e) {
      err = toAppError(e)
    } finally {
      busy = false
    }
  }

  async function remove() {
    try {
      await Projects.DeleteGitCredential(removing!.id)
    } catch (e) {
      err = toAppError(e)
    }
    removing = null
    load()
  }

  const formFields = ['name', 'host', 'username', 'token', 'caCert', 'keyPath', 'keyPassphrase', 'provider']
</script>

{#if !headless && creds === null}
  <div class="list" aria-hidden="true">
    {#each [0, 1] as i (i)}<div class="cred"><span class="sk" style="width: 18px; height: 18px"></span><span class="sk" style="width: {30 - i * 8}%; height: 10px"></span></div>{/each}
  </div>
{:else if !headless && creds?.length}
  <div class="list">
    {#each creds as c (c.id)}
      <div class="cred">
        <span class="mark lg {c.provider || 'other'}">{tk(`git.providerShort.${c.provider || 'other'}`)}</span>
        <div class="stack grow">
          <span class="name">{c.name}</span>
          <span class="small muted">{tk(`git.provider.${c.provider || 'other'}`)}{#if c.host}<span class="sep"></span><span class="mono">{c.host}</span>{/if}</span>
        </div>
        <span class="tag">{c.kind === 'ssh_key' ? t('git.sshKey') : t('git.token')}</span>
        {#if c.caCert}<span class="tag" title={t('git.caCert')}><Icon name="certificate" size={12} />{t('git.caShort')}</span>{/if}
        <span class="small faint when">{fmtRelative(c.createdAt)}</span>
        <button class="btn ghost icon sm" onclick={() => (removing = c)} title={t('common.remove')} aria-label={t('common.remove')}><Icon name="trash" size={14} /></button>
      </div>
      {#if c.kind === 'ssh_key' && c.publicKey}<div class="pub"><CopyField value={c.publicKey} /></div>{/if}
    {/each}
  </div>
{:else if !headless}
  <button class="empty" onclick={add}>
    <Icon name="plug" size={18} />
    <span><strong>{t('git.emptyTitle')}</strong><span class="small muted">{t('git.emptyText')}</span></span>
  </button>
{/if}
{#if err && !open && !headless}<ErrorCard error={err} compact />{/if}

<Dialog bind:open title={created ? t('git.deployKeyReady') : t('git.addTitle')} width={600}>
  {#if created}
    <p>{t('git.deployKeyCreated')}</p>
    <CopyField value={created.publicKey} wrap />
    <p class="small muted">{tk(`git.deployKeyWhere.${created.provider || 'other'}`, {}, t('git.deployKeyWhere.other'))}</p>
  {:else}
    <div class="providers" role="radiogroup" aria-label={t('git.provider')}>
      {#each PROVIDERS as p (p.id)}
        <button class="prov" role="radio" aria-checked={provider === p.id} onclick={() => pick(p.id)}>
          <span class="mark {p.id}">{tk(`git.providerShort.${p.id}`)}</span>
          <span>{tk(`git.provider.${p.id}`)}</span>
        </button>
      {/each}
    </div>

    <div class="opts">
      {#if provider !== 'other'}
        <Segmented label={t('git.hosting')} value={hosting} onchange={setHosting}
          options={[{ id: 'cloud', label: t('git.cloud') }, { id: 'self', label: t('git.selfHosted') }]} />
      {/if}
      <Segmented label={t('git.method')} bind:value={method}
        options={[{ id: 'token', label: t('git.token') }, { id: 'key', label: t('git.sshKey') }]} />
    </div>

    <div class="grid-2">
      <Field label={t('git.name')} id="g-name" error={fieldError(err, 'name')}>
        <input id="g-name" class="input" bind:value={form.name} maxlength="64" placeholder={tk(`git.namePlaceholder.${hosting}`)} aria-invalid={onField(err, 'name')} />
      </Field>
      <Field label={t('git.host')} id="g-host" hint={selfHosted ? t('git.hostHint') : ''} error={fieldError(err, 'host')}>
        <input id="g-host" class="input mono" bind:value={form.host} readonly={!selfHosted} placeholder="git.kantor.co.id" spellcheck="false" aria-invalid={onField(err, 'host')} />
      </Field>
    </div>

    {#if method === 'token'}
      <Field label={t('git.token')} id="g-token" hint={tk(`git.tokenHelp.${provider}`)} error={fieldError(err, 'token')}>
        <SecretInput id="g-token" bind:value={form.token} placeholder={tk(`git.tokenPlaceholder.${provider}`, {}, '')} />
      </Field>
      {#if needsUser || showAdvanced}
        <Field label={t('git.username')} id="g-user" hint={t('git.usernameHint')} error={fieldError(err, 'username')}>
          <input id="g-user" class="input mono" bind:value={form.username} spellcheck="false" aria-invalid={onField(err, 'username')} />
        </Field>
      {/if}
    {:else}
      <Segmented label={t('git.keySource')} bind:value={keySource}
        options={[{ id: 'generate', label: t('git.keyGenerate') }, { id: 'import', label: t('git.keyImport') }]} />
      {#if keySource === 'generate'}
        <p class="small muted">{t('git.deployKeyExplain')}</p>
      {:else}
        <Field label={t('addServer.keyFile')} id="g-key" error={fieldError(err, 'keyPath')}>
          <div class="row"><input id="g-key" class="input mono" value={form.keyPath} readonly placeholder={t('addServer.noFile')} /><button class="btn" onclick={pickKey}>{t('addServer.chooseFile')}</button></div>
        </Field>
        <Field label={t('addServer.keyPassphrase')} id="g-kp" hint={t('git.keyPassphraseHint')} error={fieldError(err, 'keyPassphrase')}>
          <SecretInput id="g-kp" bind:value={form.keyPassphrase} />
        </Field>
      {/if}
    {/if}

    {#if method === 'token'}
      <button class="disclose" onclick={() => (showAdvanced = !showAdvanced)} aria-expanded={showAdvanced}>
        <Icon name={showAdvanced ? 'chevron-down' : 'chevron'} size={13} />{t('common.advanced')}
      </button>
      {#if showAdvanced}
        <Field label={t('git.caCert')} id="g-ca" hint={t('git.caCertHint')} error={fieldError(err, 'caCert')}>
          <textarea id="g-ca" class="textarea mono" rows="4" bind:value={form.caCert} placeholder="-----BEGIN CERTIFICATE-----" spellcheck="false" aria-invalid={onField(err, 'caCert')}></textarea>
        </Field>
      {/if}
    {/if}

    {#if err && !onField(err, ...formFields)}<ErrorCard error={err} compact />{/if}
  {/if}
  {#snippet actions()}
    {#if created}
      <button class="btn primary" onclick={() => (open = false)}>{t('common.done')}</button>
    {:else}
      <button class="btn" onclick={() => (open = false)}>{t('common.cancel')}</button>
      <button class="btn primary" onclick={save} disabled={!canSave}>{#if busy}<span class="spin"></span>{/if}{method === 'key' && keySource === 'generate' ? t('git.generate') : t('git.save')}</button>
    {/if}
  {/snippet}
</Dialog>

<ConfirmDialog open={!!removing} title={t('git.removeTitle', { name: removing?.name ?? '' })} confirmLabel={t('common.remove')} danger onconfirm={remove} oncancel={() => (removing = null)}>
  <p>{t('git.removeText')}</p>
</ConfirmDialog>

<style>
  .cred { display: flex; align-items: center; gap: 12px; padding: 11px 12px; min-height: 52px; }
  .pv { display: grid; place-items: center; width: 30px; height: 30px; border-radius: 8px; background: var(--sunken); color: var(--ink-2); flex: none; }
  .grow { flex: 1; min-width: 0; }
  .name { font-weight: 550; }
  .sep { display: inline-block; width: 1px; height: 10px; background: var(--line-strong); margin: 0 8px; vertical-align: middle; }
  .when { min-width: 90px; text-align: right; }
  .pub { padding: 0 12px 12px 54px; border-top: 0 !important; }
  .empty { display: flex; align-items: center; gap: 14px; width: 100%; padding: 16px; border: 1px solid var(--line); border-radius: var(--r-lg); background: var(--surface); text-align: left; cursor: pointer; color: var(--muted); }
  .empty:hover { background: color-mix(in srgb, var(--surface) 100%, var(--ink) 3%); }
  .empty > span { display: flex; flex-direction: column; gap: 2px; color: var(--ink); }
  .providers { display: grid; grid-template-columns: repeat(3, 1fr); gap: 6px; }
  .prov { display: flex; align-items: center; gap: 10px; height: 44px; padding: 0 10px; border-radius: var(--r); border: 1px solid var(--line); background: var(--surface); font-weight: 500; text-align: left; cursor: pointer; transition: border-color 120ms, box-shadow 120ms; }
  .prov:hover { border-color: var(--line-strong); }
  .prov[aria-checked='true'] { border-color: var(--ink); box-shadow: 0 0 0 1px var(--ink); }
  .mark { display: grid; place-items: center; width: 24px; height: 24px; border-radius: 6px; font-size: 10.5px; font-weight: 700; letter-spacing: -0.02em; color: #fff; flex: none; }
  .mark.lg { width: 30px; height: 30px; border-radius: 8px; font-size: 11.5px; }
  .mark.github { background: #24292f; }
  .mark.gitlab { background: #e2432a; }
  .mark.bitbucket { background: #2563d8; }
  .mark.azure { background: #0a78d4; }
  .mark.gitea { background: #5d9b3c; }
  .mark.other { background: var(--sunken); color: var(--ink-2); box-shadow: inset 0 0 0 1px var(--line-strong); }
  .opts { display: flex; flex-wrap: wrap; gap: 8px; }
  .disclose { align-self: flex-start; display: inline-flex; align-items: center; gap: 4px; padding: 0; border: 0; background: none; color: var(--muted); font-size: var(--step--1); font-weight: 500; cursor: pointer; }
  .disclose:hover { color: var(--ink); }
  .row .input { flex: 1; }
</style>
