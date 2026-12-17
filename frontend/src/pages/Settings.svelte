<script lang="ts">
  import { onMount } from 'svelte'
  import { System, toAppError, type AppError, type MCPStatus } from '../lib/api'
  import { app } from '../lib/stores/app.svelte'
  import { toasts } from '../lib/stores/toasts.svelte'
  import { t, i18n } from '../lib/i18n.svelte'
  import Icon from '../lib/components/Icon.svelte'
  import Segmented from '../lib/components/Segmented.svelte'
  import ErrorCard from '../lib/components/ErrorCard.svelte'
  import GitAccess from '../lib/components/GitAccess.svelte'
  import Logo from '../lib/components/Logo.svelte'
  import CopyField from '../lib/components/CopyField.svelte'
  import PortalSettings from '../lib/components/PortalSettings.svelte'
  import { isPortal } from '../lib/portal.svelte'
  import { updates } from '../lib/stores/update.svelte'

  let err = $state<AppError | null>(null)
  let git: GitAccess | undefined = $state()
  let version = $state('')
  let pulling = $state(false)

  let language = $state(i18n.locale as string)
  let theme = $state(app.settings?.theme ?? 'system')
  $effect(() => {
    if (language !== app.settings?.language) app.setSetting('language', language)
  })
  $effect(() => {
    if (theme !== app.settings?.theme) app.setSetting('theme', theme)
  })

  // Assistant access (MCP)
  let mcp = $state<MCPStatus | null>(null)
  let mcpClient = $state('claude')
  onMount(async () => {
    version = await System.AppVersion()
    // Assistant access and the portal belong to the computer itself.
    if (!isPortal) mcp = await System.MCPStatus()
  })

  async function setMcp(key: string, value: string) {
    err = null
    try {
      await System.SetSetting(key, value)
    } catch (e) {
      err = toAppError(e)
    }
    mcp = await System.MCPStatus()
  }

  const quote = (s: string) => (/[\s"']/.test(s) ? JSON.stringify(s) : s)
  const mcpSnippet = $derived(
    !mcp ? '' : mcpClient === 'claude'
      ? `claude mcp add hantra -- ${quote(mcp.command)} mcp`
      : JSON.stringify({ mcpServers: { hantra: { command: mcp.command, args: ['mcp'] } } }, null, 2),
  )

  const upd = $derived(updates.status)
  const updLine = $derived(
    !upd ? '' : upd.available ? t('update.statusAvailable', { version: upd.latest })
      : upd.errorCode ? t('update.statusError')
      : upd.checkedAt ? t('update.statusLatest', { version: upd.current })
      : t('update.statusIdle', { version: upd.current }),
  )

  async function pull() {
    pulling = true
    try {
      await System.PullKamal()
      await app.refresh()
      toasts.push(t('onboard.kamal.ready'))
    } catch (e) {
      err = toAppError(e)
    } finally {
      pulling = false
    }
  }
</script>

<div class="page narrow">
  <header class="page-head"><div class="titles"><h1>{t('settings.title')}</h1></div></header>

  <div class="section">
    <div class="setting">
      <div><h2>{t('settings.language')}</h2><p class="small muted">{t('settings.languageText')}</p></div>
      <Segmented label={t('settings.language')} bind:value={language} options={[{ id: 'en', label: 'English' }, { id: 'id', label: 'Bahasa Indonesia' }]} />
    </div>
    <div class="setting">
      <div><h2>{t('settings.theme')}</h2><p class="small muted">{t('settings.themeText')}</p></div>
      <Segmented label={t('settings.theme')} bind:value={theme} options={[{ id: 'system', label: t('settings.themeSystem') }, { id: 'light', label: t('settings.themeLight') }, { id: 'dark', label: t('settings.themeDark') }]} />
    </div>
  </div>

  {#if mcp}
    <div class="section">
      <div class="setting">
        <div><h2>{t('mcp.title')}</h2><p class="small muted">{t('mcp.text')}</p></div>
        <Segmented label={t('mcp.title')} value={mcp.level} onchange={(v) => setMcp('mcp_level', v)}
          options={[{ id: 'off', label: t('mcp.off') }, { id: 'read', label: t('mcp.read') }, { id: 'deploy', label: t('mcp.deploy') }]} />
      </div>
      {#if mcp.level !== 'off'}
        {#if mcp.level === 'deploy'}
          <label class="check"><input type="checkbox" checked={mcp.confirm} onchange={(e) => setMcp('mcp_confirm', e.currentTarget.checked ? '1' : '0')} />{t('mcp.confirm')}</label>
        {/if}
        <div class="connect">
          <div class="row">
            <span class="small muted">{t('mcp.connect')}</span>
            <span class="spacer"></span>
            <Segmented label={t('mcp.connect')} bind:value={mcpClient} options={[{ id: 'claude', label: 'Claude Code' }, { id: 'json', label: t('mcp.otherClients') }]} />
          </div>
          <CopyField value={mcpSnippet} wrap />
          {#if !mcp.listening}<p class="small bad">{t('mcp.notListening')}</p>{/if}
        </div>
      {/if}
    </div>
  {/if}

  {#if !isPortal}<PortalSettings />{/if}

  <div class="section">
    <div class="section-head">
      <div class="stack"><h2>{t('git.title')}</h2><p class="small muted">{t('git.text')}</p></div>
      <span class="spacer"></span>
      <button class="btn sm" onclick={() => git?.add()}><Icon name="plus" size={13} />{t('git.add')}</button>
    </div>
    <GitAccess bind:this={git} />
  </div>

  <div class="section">
    <div class="section-head"><h2>{t('settings.engine')}</h2></div>
    <dl class="kv-grid">
      <dt>{t('settings.kamalImage')}</dt>
      <dd class="row"><code class="selectable">{app.settings?.kamalImage}</code>
        {#if app.status?.kamalReady}<span class="ok small">{t('settings.downloaded')}</span>{:else}<button class="btn sm" onclick={pull} disabled={pulling}>{#if pulling}<span class="spin"></span>{/if}{t('onboard.kamal.download')}</button>{/if}
      </dd>
      <dt>Docker</dt>
      <dd>{app.status?.docker?.running ? `${app.status.docker.serverVersion} (${app.status.docker.context || 'default'})` : t('docker.stopped')}</dd>
      <dt>{t('settings.dataDir')}</dt>
      <dd><code class="selectable">{app.settings?.dataDir}</code></dd>
    </dl>
    {#if err}<ErrorCard error={err} compact />{/if}
  </div>

  {#if upd}
    <div class="section">
      <div class="setting">
        <div><h2>{t('update.settingsTitle')}</h2><p class="small muted">{updLine}</p></div>
        {#if upd.available}
          <button class="btn sm primary" onclick={() => (updates.open = true)}>{t('update.see')}</button>
        {:else}
          <button class="btn sm" onclick={() => updates.check()} disabled={updates.checking}>{#if updates.checking}<span class="spin"></span>{/if}{t('update.checkNow')}</button>
        {/if}
      </div>
      <label class="check"><input type="checkbox" checked={upd.auto} onchange={(e) => updates.setAuto(e.currentTarget.checked)} />{t('update.auto')}</label>
    </div>
  {/if}

  <div class="section about">
    <Logo size={32} />
    <div class="stack">
      <strong>Hantra {version}</strong>
      <span class="small muted">{t('onboard.tagline')} {t('settings.madeBy')} <a href="https://naqara.dev" target="_blank" rel="noreferrer">Naqara Dev</a></span>
    </div>
  </div>
</div>

<style>
  .narrow { max-width: 820px; }
  .setting { display: flex; align-items: center; gap: 24px; padding: 6px 0; }
  .setting > div { flex: 1; display: flex; flex-direction: column; gap: 2px; }
  .setting h2 { font-size: var(--step-0); }
  .connect { display: flex; flex-direction: column; gap: 8px; }
  .bad { color: var(--bad); }
  .ok { color: var(--ok); font-weight: 500; }
  .about { flex-direction: row; align-items: center; gap: 14px; padding-top: 24px; border-top: 1px solid var(--line); }
  .about a { color: var(--ink); }
</style>
