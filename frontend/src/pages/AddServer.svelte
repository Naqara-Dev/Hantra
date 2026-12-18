<script lang="ts">
  import { isPortal } from '../lib/portal.svelte'
  import { Servers, toAppError, type AppError, type HostKeyInfo, type Server } from '../lib/api'
  import { router } from '../lib/stores/router.svelte'
  import { t, tk } from '../lib/i18n.svelte'
  import Icon from '../lib/components/Icon.svelte'
  import Field from '../lib/components/Field.svelte'
  import ErrorCard from '../lib/components/ErrorCard.svelte'
  import SecretInput from '../lib/components/SecretInput.svelte'
  import CopyField from '../lib/components/CopyField.svelte'
  import Segmented from '../lib/components/Segmented.svelte'
  import ServerFacts from '../lib/components/ServerFacts.svelte'
  import KeyPicker from '../lib/components/KeyPicker.svelte'
  import { fieldError, issueMsg, onField } from '../lib/forms'
  import * as v from '../lib/validate'

  type Step = 'connect' | 'access' | 'identity' | 'install' | 'done'
  const order: Step[] = ['connect', 'access', 'identity', 'install', 'done']
  let step = $state<Step>('connect')

  let name = $state('')
  let host = $state('')
  let port = $state(22)
  let user = $state('root')
  let method = $state<'generate' | 'existing'>('generate')
  let keyPath = $state('')
  let keyData = $state('')
  let keyEncrypted = $state(false)
  let keyReady = $state(false)
  let keyPass = $state('')
  let needPass = $state(false)
  let hostKey = $state<HostKeyInfo | null>(null)
  let server = $state<Server | null>(null)
  let installWith = $state('password')
  let password = $state('')
  let command = $state('')
  let busy = $state(false)
  let err = $state<AppError | null>(null)

  async function run(fn: () => Promise<void>) {
    busy = true
    err = null
    try {
      await fn()
    } catch (e) {
      err = toAppError(e)
      if (err.code === 'KEY_PASSPHRASE_REQUIRED') needPass = true
      // A problem with the address belongs on the first step, next to the field.
      if (onField(err, 'name', 'host', 'port', 'user')) {
        touched = true
        step = 'connect'
      } else if (onField(err, 'keyPath') || err.code === 'KEY_INVALID') {
        // A key that cannot be read belongs next to the key picker.
        step = 'access'
      }
    } finally {
      busy = false
    }
  }

  // "Test connection" on the first step: reaches the SSH server without
  // logging in. The answer is reused as long as the address stays the same.
  let probe = $state<HostKeyInfo | null>(null)
  let probedFor = $state('')
  let probing = $state(false)
  let probeErr = $state<AppError | null>(null)
  const addrKey = $derived(`${host.trim()}:${Number(port)}`)

  async function testConn() {
    touched = true
    if (!connectOk) return
    probing = true
    probe = null
    probeErr = null
    try {
      probe = await Servers.ScanHostKey(host.trim(), Number(port))
      probedFor = addrKey
    } catch (e) {
      probeErr = toAppError(e)
    } finally {
      probing = false
    }
  }

  const scan = () =>
    run(async () => {
      hostKey = probe && probedFor === addrKey ? probe : await Servers.ScanHostKey(host.trim(), Number(port))
      step = 'identity'
    })

  const create = () =>
    run(async () => {
      server = await Servers.Create({
        name: name.trim() || host.trim(), host: host.trim(), port: Number(port), user: user.trim() || 'root',
        authMethod: method, keyPath: isPortal ? '' : keyPath, keyData, keyPassphrase: keyPass, hostKey: hostKey!.key,
      })
      keyPass = ''
      if (server!.keyInstalled) step = 'done'
      else if (method === 'existing') {
        // The chosen key was not accepted by the server yet.
        step = 'install'
      } else step = 'install'
      command = (await Servers.InstallCommand(server!.id)) ?? ''
    })

  const install = () =>
    run(async () => {
      server = await Servers.InstallKey(server!.id, password)
      password = ''
      step = 'done'
    })

  const test = () =>
    run(async () => {
      server = await Servers.Test(server!.id)
      step = 'done'
    })

  // A different key may not need the passphrase the last one asked for.
  $effect(() => {
    void keyPath
    void keyData
    needPass = false
  })

  const idx = $derived(order.indexOf(step))

  // Shown once the user leaves a field or tries to continue, not on first keystroke.
  let touched = $state(false)
  const hostIssue = $derived(v.host(host))
  const portIssue = $derived(v.port(port))
  const userIssue = $derived(v.user(user))
  const nameIssue = $derived(name.trim() ? v.text(name, 64) : null)
  const connectOk = $derived(!hostIssue && !portIssue && !userIssue && !nameIssue)
  const msg = (field: string, issue: v.Issue) => (touched || field === 'name' ? issueMsg(field, issue) : '') || fieldError(err, field)

  function next() {
    touched = true
    if (connectOk) {
      err = null
      step = 'access'
    }
  }
</script>

<div class="page narrow">
  <button class="back" onclick={() => router.back({ name: 'servers' })}><Icon name="back" size={16} />{t('nav.servers')}</button>
  <header class="page-head">
    <div class="titles"><h1>{t('addServer.title')}</h1><p>{t('addServer.subtitle')}</p></div>
  </header>

  <ol class="wizard" aria-label={t('addServer.title')}>
    {#each order.slice(0, 4) as s, i (s)}
      <li class:current={step === s} class:done={i < idx} aria-current={step === s ? 'step' : undefined}>{tk('addServer.step.' + s)}</li>
    {/each}
  </ol>

  {#if step === 'connect'}
    <div class="section">
      <div class="grid-2">
        <Field label={t('addServer.host')} hint={t('addServer.hostHint')} id="s-host" error={msg('host', hostIssue)}>
          <input id="s-host" class="input mono" bind:value={host} placeholder="203.0.113.10" spellcheck="false" autocomplete="off" maxlength="255"
            aria-invalid={!!msg('host', hostIssue)} onblur={() => host.trim() && (touched = true)} onkeydown={(e) => e.key === 'Enter' && next()} />
        </Field>
        <Field label={t('addServer.name')} hint={t('addServer.nameHint')} id="s-name" error={msg('name', nameIssue)}>
          <input id="s-name" class="input" bind:value={name} placeholder={host || t('addServer.namePlaceholder')} maxlength="64" aria-invalid={!!msg('name', nameIssue)} />
        </Field>
        <Field label={t('addServer.user')} hint={t('addServer.userHint')} id="s-user" error={msg('user', userIssue)}>
          <input id="s-user" class="input mono" bind:value={user} spellcheck="false" autocomplete="off" maxlength="32" aria-invalid={!!msg('user', userIssue)} />
        </Field>
        <Field label={t('addServer.port')} id="s-port" error={msg('port', portIssue)}>
          <input id="s-port" class="input tnum" type="number" bind:value={port} min="1" max="65535" step="1" aria-invalid={!!msg('port', portIssue)} />
        </Field>
      </div>
      {#if err && !onField(err, 'name', 'host', 'port', 'user')}<ErrorCard error={err} compact />{/if}
      {#if probe && probedFor === addrKey}
        <div class="note reach" role="status"><Icon name="circle-check" size={16} /><span>{probe.software ? t('addServer.testOk', { ms: probe.latencyMs, software: probe.software }) : t('addServer.testOkPlain', { ms: probe.latencyMs })}</span></div>
      {:else if probeErr}
        <ErrorCard error={probeErr} compact />
      {/if}
      {#if user.trim() && user.trim() !== 'root' && !userIssue}
        <div class="note warn"><Icon name="info" size={16} /><span>{t('addServer.nonRoot')}</span></div>
      {/if}
      <div class="row foot">
        <button class="btn" disabled={!host.trim() || probing} onclick={testConn}>{#if probing}<span class="spin"></span>{/if}{t('addServer.test')}</button>
        <span class="spacer"></span>
        <button class="btn primary" disabled={!host.trim() || (touched && !connectOk)} onclick={next}>{t('common.continue')}</button>
      </div>
    </div>

  {:else if step === 'access'}
    <div class="section">
      <div class="choices">
        <button class="choice" aria-pressed={method === 'generate'} onclick={() => (method = 'generate')}>
          <strong>{t('addServer.generate')} <em>{t('common.recommended')}</em></strong>
          <span>{t('addServer.generateText')}</span>
        </button>
        <button class="choice" aria-pressed={method === 'existing'} onclick={() => (method = 'existing')}>
          <strong>{t('addServer.existing')}</strong>
          <span>{t('addServer.existingText')}</span>
        </button>
      </div>
      {#if method === 'existing'}
        <Field label={t('keyPick.label')} id="s-key">
          <KeyPicker id="s-key" bind:path={keyPath} bind:data={keyData} bind:encrypted={keyEncrypted} bind:ready={keyReady} error={fieldError(err, 'keyPath')} onerror={(e) => (err = e)} />
        </Field>
        {#if needPass || keyEncrypted}
          <Field label={t('addServer.keyPassphrase')} hint={t('addServer.keyPassphraseHint')} id="s-kp"><SecretInput id="s-kp" bind:value={keyPass} /></Field>
        {/if}
      {/if}
      {#if err && !onField(err, 'keyPath')}<ErrorCard error={err} compact />{/if}
      <div class="row foot">
        <button class="btn" onclick={() => (step = 'connect')}>{t('common.back')}</button>
        <span class="spacer"></span>
        <button class="btn primary" disabled={busy || (method === 'existing' && !keyReady)} onclick={scan}>{#if busy}<span class="spin"></span>{/if}{t('addServer.connect')}</button>
      </div>
    </div>

  {:else if step === 'identity'}
    <div class="section">
      <div class="identity">
        <Icon name="fingerprint" size={26} stroke={1.4} />
        <div class="stack">
          <h2>{t('addServer.identityTitle', { host })}</h2>
          <p class="muted">{t('addServer.identityText')}</p>
          <code class="fp selectable">{hostKey?.fingerprint}</code>
          <span class="small muted">{hostKey?.algorithm}</span>
        </div>
      </div>
      {#if err}<ErrorCard error={err} compact />{/if}
      {#if needPass}
        <Field label={t('addServer.keyPassphrase')} hint={t('addServer.keyPassphraseHint')} id="s-kp2"><SecretInput id="s-kp2" bind:value={keyPass} onenter={create} /></Field>
      {/if}
      <div class="row foot">
        <button class="btn" onclick={() => (step = 'access')}>{t('common.back')}</button>
        <span class="spacer"></span>
        <button class="btn primary" disabled={busy} onclick={create}>{#if busy}<span class="spin"></span>{/if}{t('addServer.trust')}</button>
      </div>
    </div>

  {:else if step === 'install'}
    <div class="section">
      <p class="lead">{method === 'existing' ? t('addServer.existingNotAccepted') : t('addServer.installText')}</p>
      <Segmented label={t('addServer.installHow')} bind:value={installWith} options={[{ id: 'password', label: t('addServer.withPassword') }, { id: 'console', label: t('addServer.withConsole') }]} />
      {#if installWith === 'password'}
        <Field label={t('addServer.password', { user })} hint={t('addServer.passwordHint')} id="s-pw"><SecretInput id="s-pw" bind:value={password} onenter={install} autofocus /></Field>
        {#if err}<ErrorCard error={err} compact />{/if}
        <div class="row foot"><span class="spacer"></span><button class="btn primary" disabled={!password || busy} onclick={install}>{#if busy}<span class="spin"></span>{/if}{t('addServer.installKey')}</button></div>
      {:else}
        <p class="muted">{t('addServer.consoleText')}</p>
        <CopyField value={command} wrap />
        {#if err}<ErrorCard error={err} compact />{/if}
        <div class="row foot"><span class="spacer"></span><button class="btn primary" disabled={busy} onclick={test}>{#if busy}<span class="spin"></span>{/if}{t('addServer.pastedTest')}</button></div>
      {/if}
    </div>

  {:else if step === 'done' && server}
    <div class="section">
      <div class="done"><Icon name="check" size={20} stroke={2.2} /><div><h2>{t('addServer.doneTitle', { name: server.name })}</h2><p class="muted">{t('addServer.doneText')}</p></div></div>
      <ServerFacts {server} />
      {#if method === 'generate' && installWith === 'password'}
        <div class="note"><Icon name="shield" size={16} /><span>{t('addServer.passwordOffTip')}</span></div>
      {/if}
      <div class="row foot">
        <button class="btn" onclick={() => router.go({ name: 'server', id: server!.id })}>{t('servers.open')}</button>
        <span class="spacer"></span>
        <button class="btn primary" onclick={() => router.go({ name: 'project-new' })}><Icon name="plus" size={15} />{t('projects.add')}</button>
      </div>
    </div>
  {/if}
</div>

<style>
  .reach :global(svg) { color: var(--ok); }
  .narrow { max-width: 760px; }
  .choices { display: grid; grid-template-columns: 1fr 1fr; gap: 12px; }
  .choice { text-align: left; padding: 16px 18px; border-radius: var(--r-lg); border: 1.5px solid var(--line); background: var(--surface); display: flex; flex-direction: column; gap: 4px; cursor: pointer; }
  .choice:hover { border-color: var(--line-strong); }
  .choice[aria-pressed='true'] { border-color: var(--ink); box-shadow: inset 0 0 0 1px var(--ink); }
  .choice span { color: var(--ink-2); font-size: var(--step--1); }
  .choice em { font-style: normal; font-size: 12px; font-weight: 500; margin-left: 6px; padding: 1px 7px; border-radius: 10px; background: var(--signal-soft); }
  .identity { display: flex; gap: 16px; padding: 4px 0 8px; }
  .identity > :global(svg) { color: var(--ink-2); flex: none; }
  .identity .stack { gap: 8px; min-width: 0; }
  .fp { font-size: 13.5px; padding: 10px 12px; border-radius: var(--r); background: var(--sunken); word-break: break-all; }
  .lead { color: var(--ink-2); }
  .done { display: flex; gap: 14px; align-items: flex-start; }
  .done > :global(svg) { color: var(--ok); margin-top: 3px; }
  .foot { margin-top: 10px; }
</style>
