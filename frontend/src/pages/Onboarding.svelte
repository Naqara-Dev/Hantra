<script lang="ts">
  import { isPortal } from '../lib/portal.svelte'
  import { onMount } from 'svelte'
  import { Events } from '@wailsio/runtime'
  import { System, Vault, toAppError, type AppError, type PullProgress } from '../lib/api'
  import { app } from '../lib/stores/app.svelte'
  import { t, tk, tIn, i18n, type Locale } from '../lib/i18n.svelte'
  import Icon from '../lib/components/Icon.svelte'
  import ErrorCard from '../lib/components/ErrorCard.svelte'
  import SecretInput from '../lib/components/SecretInput.svelte'

  type Step = 'language' | 'docker' | 'vault' | 'kamal'
  const steps: Step[] = ['language', 'docker', 'vault', 'kamal']
  let step = $state<Step>('language')
  const index = $derived(steps.indexOf(step))

  let checking = $state(false)
  // A server usually has no keychain, so the browser setup starts with a passphrase.
  let vaultMode = $state<'keychain' | 'passphrase'>(isPortal ? 'passphrase' : 'keychain')
  let pass1 = $state('')
  let pass2 = $state('')
  let vaultErr = $state<AppError | null>(null)
  let busy = $state(false)
  let pull = $state<PullProgress | null>(null)
  let pullErr = $state<AppError | null>(null)
  let pulling = $state(false)

  const docker = $derived(app.status?.docker)
  const os = navigator.userAgent.includes('Mac') ? 'mac' : navigator.userAgent.includes('Win') ? 'win' : 'linux'

  onMount(() => {
    if (app.status?.vault.initialized) step = 'kamal'
    return Events.On('kamal:pull', (ev) => (pull = ev.data as PullProgress))
  })

  // Starting Docker after reading the message should be enough: check
  // again every few seconds instead of waiting for a click.
  $effect(() => {
    if (step !== 'docker' || docker?.running) return
    const id = setInterval(() => {
      if (!checking) app.refresh()
    }, 3000)
    return () => clearInterval(id)
  })

  // The one-time download starts as soon as this step shows.
  $effect(() => {
    if (step === 'kamal' && app.status && !app.status.kamalReady && !pulling && !pullErr && !pull) startPull()
  })

  let opening = $state(false)
  let openErr = $state<AppError | null>(null)
  async function openDocker() {
    opening = true
    openErr = null
    try {
      await System.OpenDocker()
    } catch (e) {
      openErr = toAppError(e)
    } finally {
      // The check above notices when it is up; keep the spinner a moment.
      setTimeout(() => (opening = false), 4000)
    }
  }

  const passShort = $derived(vaultMode === 'passphrase' && pass1.length > 0 && pass1.length < 8)
  const passMismatch = $derived(vaultMode === 'passphrase' && pass2.length > 0 && pass1 !== pass2 && pass2.length >= pass1.length)

  async function pickLanguage(l: Locale) {
    await app.setSetting('language', l)
  }

  async function recheck() {
    checking = true
    await app.refresh()
    checking = false
  }

  async function setupVault() {
    vaultErr = null
    if (vaultMode === 'passphrase' && pass1 !== pass2) {
      vaultErr = { code: 'PASSPHRASE_MISMATCH', params: {}, detail: '' }
      return
    }
    busy = true
    try {
      await Vault.Setup(vaultMode, vaultMode === 'passphrase' ? pass1 : '')
      pass1 = pass2 = ''
      await app.refresh()
      step = 'kamal'
    } catch (e) {
      vaultErr = toAppError(e)
    } finally {
      busy = false
    }
  }

  async function startPull() {
    pullErr = null
    pulling = true
    try {
      await System.PullKamal()
      await app.refresh()
    } catch (e) {
      pullErr = toAppError(e)
    } finally {
      pulling = false
    }
  }

  async function finish() {
    await app.setSetting('onboarded', '1')
  }

  const installLinks: Record<string, { label: string; url: string }[]> = {
    mac: [
      { label: 'Docker Desktop', url: 'https://docs.docker.com/desktop/setup/install/mac-install/' },
      { label: 'OrbStack', url: 'https://orbstack.dev/download' },
    ],
    win: [{ label: 'Docker Desktop', url: 'https://docs.docker.com/desktop/setup/install/windows-install/' }],
    linux: [
      { label: 'Docker Engine', url: 'https://docs.docker.com/engine/install/' },
      { label: 'Docker Desktop', url: 'https://docs.docker.com/desktop/setup/install/linux/' },
    ],
  }
</script>

<div class="onboard">
  <div class="drag" aria-hidden="true"></div>
  <aside>
    <svg width="34" height="34" viewBox="0 0 24 24" aria-hidden="true">
      <rect x="2" y="2" width="20" height="20" rx="6" fill="var(--signal)" />
      <path d="M7 7v10M17 7v10M7 12h10" stroke="var(--signal-ink)" stroke-width="2.2" stroke-linecap="round" fill="none" />
    </svg>
    <h1>{t('onboard.tagline')}</h1>
    <p>{t('onboard.intro')}</p>
    <ol class="steps">
      {#each steps as s, i (s)}
        <li class:done={i < index} class:current={i === index}>
          <span class="n">{#if i < index}<Icon name="check" size={12} stroke={2.4} />{:else}{i + 1}{/if}</span>
          {tk(`onboard.step.${s}`)}
        </li>
      {/each}
    </ol>
  </aside>

  <section>
    {#if step === 'language'}
      <h2>{t('onboard.language.title')}</h2>
      <p class="lead">{t('onboard.language.text')}</p>
      <div class="choices">
        <button class="choice" aria-pressed={i18n.locale === 'en'} onclick={() => pickLanguage('en')}>
          <strong>English</strong><span>{tIn('en', 'onboard.tagline')}</span>
        </button>
        <button class="choice" aria-pressed={i18n.locale === 'id'} onclick={() => pickLanguage('id')}>
          <strong>Bahasa Indonesia</strong><span>{tIn('id', 'onboard.tagline')}</span>
        </button>
      </div>
      <div class="next"><button class="btn primary lg" onclick={() => (step = 'docker')}>{t('common.continue')}</button></div>

    {:else if step === 'docker'}
      <h2>{t('onboard.docker.title')}</h2>
      <p class="lead">{t('onboard.docker.text')}</p>
      {#if docker?.running}
        <div class="ok-card">
          <Icon name="check" size={18} stroke={2.2} />
          <div>
            <strong>{t('onboard.docker.ready')}</strong>
            <p class="small muted">{t('onboard.docker.version', { version: docker.serverVersion, context: docker.context || 'default' })}</p>
          </div>
        </div>
      {:else}
        <ErrorCard error={{ code: docker?.installed ? 'DOCKER_NOT_RUNNING' : 'DOCKER_NOT_INSTALLED', params: {}, detail: '' }}>
          {#snippet actions()}
            {#if !docker?.installed}
              {#each installLinks[os] as l (l.url)}
                <a class="btn sm" href={l.url} target="_blank" rel="noreferrer"><Icon name="external" size={14} />{l.label}</a>
              {/each}
            {:else if !isPortal}
              <button class="btn sm primary" onclick={openDocker} disabled={opening}>{#if opening}<span class="spin"></span>{/if}{t('ready.fix.openDocker')}</button>
            {/if}
          {/snippet}
        </ErrorCard>
      {/if}
      {#if openErr && !docker?.running}<ErrorCard error={openErr} compact />{/if}
      <div class="next">
        <button class="btn" onclick={recheck} disabled={checking}>
          {#if checking}<span class="spin"></span>{:else}<Icon name="refresh" size={15} />{/if}{t('docker.recheck')}
        </button>
        <button class="btn primary lg" disabled={!docker?.running} onclick={() => (step = app.status?.vault.initialized ? 'kamal' : 'vault')}>{t('common.continue')}</button>
      </div>

    {:else if step === 'vault'}
      <h2>{t('onboard.vault.title')}</h2>
      <p class="lead">{t('onboard.vault.text')}</p>
      <div class="choices col">
        <button class="choice" aria-pressed={vaultMode === 'keychain'} onclick={() => (vaultMode = 'keychain')}>
          <strong>{t('vault.mode.keychain')} <em>{t('common.recommended')}</em></strong>
          <span>{t('vault.mode.keychainText')}</span>
        </button>
        <button class="choice" aria-pressed={vaultMode === 'passphrase'} onclick={() => (vaultMode = 'passphrase')}>
          <strong>{t('vault.mode.passphrase')}</strong>
          <span>{t('vault.mode.passphraseText')}</span>
        </button>
      </div>
      {#if vaultMode === 'passphrase'}
        <div class="grid-2 pass">
          <label class="stack gap"><span class="small">{t('vault.passphrase')}</span><SecretInput bind:value={pass1} />
            <span class="small" class:muted={!passShort} class:bad={passShort}>{passShort ? t('vault.passphraseMore', { n: 8 - pass1.length }) : t('vault.passphraseMin')}</span></label>
          <label class="stack gap"><span class="small">{t('vault.passphraseAgain')}</span><SecretInput bind:value={pass2} onenter={setupVault} />
            {#if passMismatch}<span class="small bad">{t('vault.passphraseNoMatch')}</span>{/if}</label>
        </div>
        <p class="small muted">{t('vault.passphraseWarning')}</p>
      {/if}
      {#if vaultErr}<ErrorCard error={vaultErr} compact />{/if}
      <div class="next">
        <button class="btn primary lg" onclick={setupVault} disabled={busy || (vaultMode === 'passphrase' && (pass1.length < 8 || pass1 !== pass2))}>
          {#if busy}<span class="spin"></span>{/if}{t('onboard.vault.create')}
        </button>
      </div>

    {:else}
      <h2>{t('onboard.kamal.title')}</h2>
      <p class="lead">{t('onboard.kamal.text')}</p>
      {#if app.status?.kamalReady}
        <div class="ok-card">
          <Icon name="check" size={18} stroke={2.2} />
          <div><strong>{t('onboard.kamal.ready')}</strong><p class="small muted mono">{app.status.kamalImage}</p></div>
        </div>
      {:else}
        <div class="progress">
          <div class="bar"><span style:width="{Math.round((pull?.fraction ?? 0) * 100)}%"></span></div>
          <div class="row small muted">
            <span class="mono">{app.status?.kamalImage}</span>
            <span class="spacer"></span>
            {#if pull?.layers}<span>{t('onboard.kamal.layers', { done: pull.done, total: pull.layers })}</span>{/if}
          </div>
        </div>
        {#if pullErr}<ErrorCard error={pullErr} compact />{/if}
      {/if}
      <div class="next">
        {#if !app.status?.kamalReady && !pulling}
          <button class="btn" onclick={startPull}><Icon name="refresh" size={15} />{t('onboard.kamal.download')}</button>
        {/if}
        <button class="btn deploy lg" disabled={!app.status?.kamalReady} onclick={finish}>{t('onboard.finish')}</button>
      </div>
    {/if}
  </section>
</div>

<style>
  .bad { color: var(--bad); }
  .onboard { height: 100%; display: grid; grid-template-columns: minmax(300px, 0.9fr) 1.3fr; background: var(--bg); position: relative; }
  .drag { position: absolute; inset: 0 0 auto 0; height: 36px; --wails-draggable: drag; }
  aside { padding: 72px 48px 48px; display: flex; flex-direction: column; gap: 16px; background: var(--sunken); border-right: 1px solid var(--line); }
  aside h1 { font-size: var(--step-4); line-height: 1.1; max-width: 14ch; margin-top: 18px; text-wrap: balance; }
  aside p { color: var(--ink-2); max-width: 36ch; }
  .steps { list-style: none; padding: 0; margin: auto 0 0; display: flex; flex-direction: column; gap: 12px; }
  .steps li { display: flex; align-items: center; gap: 12px; color: var(--muted); font-weight: 500; }
  .steps li.current { color: var(--ink); }
  .steps li.done { color: var(--ink-2); }
  .n { width: 24px; height: 24px; border-radius: 50%; display: grid; place-items: center; border: 1.5px solid var(--line-strong); font-size: 12px; font-variant-numeric: tabular-nums; }
  .current .n { border-color: var(--ink); background: var(--ink); color: var(--bg); }
  .done .n { background: var(--signal); border-color: var(--signal-line); color: var(--signal-ink); }
  section { padding: 96px 64px 48px; display: flex; flex-direction: column; gap: 16px; max-width: 680px; overflow: auto; }
  section h2 { font-size: var(--step-3); }
  .lead { color: var(--ink-2); max-width: 56ch; margin-bottom: 8px; }
  .choices { display: grid; grid-template-columns: 1fr 1fr; gap: 12px; }
  .choices.col { grid-template-columns: 1fr; }
  .choice { text-align: left; padding: 16px 18px; border-radius: var(--r-lg); border: 1.5px solid var(--line); background: var(--surface); display: flex; flex-direction: column; gap: 4px; cursor: pointer; }
  .choice:hover { border-color: var(--line-strong); }
  .choice[aria-pressed='true'] { border-color: var(--ink); box-shadow: inset 0 0 0 1px var(--ink); }
  .choice span { color: var(--ink-2); font-size: var(--step--1); }
  .choice em { font-style: normal; font-size: 12px; font-weight: 500; margin-left: 6px; padding: 1px 7px; border-radius: 10px; background: var(--signal-soft); }
  .next { display: flex; gap: 10px; justify-content: flex-end; align-items: center; margin-top: 12px; }
  .ok-card { display: flex; gap: 12px; padding: 16px 18px; border-radius: var(--r-lg); background: var(--ok-soft); color: var(--ink); }
  .ok-card > :global(svg) { color: var(--ok); margin-top: 2px; }
  .gap { gap: 6px; }
  .pass { margin-top: 4px; }
  .progress { display: flex; flex-direction: column; gap: 8px; }
  .bar { height: 8px; border-radius: 8px; background: var(--sunken); overflow: hidden; border: 1px solid var(--line); }
  .bar span { display: block; height: 100%; background: var(--signal); transition: width 300ms; }
</style>
