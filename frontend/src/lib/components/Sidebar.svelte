<script lang="ts">
  import { t, type MessageKey } from '../i18n.svelte'
  import { app } from '../stores/app.svelte'
  import { router } from '../stores/router.svelte'
  import { Vault } from '../api'
  import Icon from './Icon.svelte'
  import Logo from './Logo.svelte'
  import { isPortal, signOut } from '../portal.svelte'
  import { updates } from '../stores/update.svelte'

  const items: { id: 'projects' | 'servers' | 'vault' | 'history' | 'settings'; icon: string; label: MessageKey }[] = [
    { id: 'projects', icon: 'projects', label: 'nav.projects' },
    { id: 'servers', icon: 'server', label: 'nav.servers' },
    { id: 'vault', icon: 'vault', label: 'nav.vault' },
    { id: 'history', icon: 'history', label: 'nav.history' },
  ]

  const docker = $derived(app.status?.docker)
  const vault = $derived(app.status?.vault)
  const canLock = $derived(!!vault?.initialized && !vault.locked && vault.mode === 'passphrase')
  let checking = $state(false)

  async function lock() {
    await Vault.Lock()
    await app.refresh()
  }
  async function recheck() {
    checking = true
    await app.refresh()
    checking = false
  }
</script>

<nav class="side" class:mac={app.isMac} aria-label={t('nav.label')}>
  <div class="brand">
    <Logo size={22} />
    <span>Hantra</span>
  </div>

  <ul>
    {#each items as it (it.id)}
      <li>
        <button class="item" aria-current={router.section() === it.id ? 'page' : undefined} onclick={() => router.go({ name: it.id })}>
          <Icon name={it.icon} size={16} />
          <span>{t(it.label)}</span>
        </button>
      </li>
    {/each}
  </ul>

  <div class="spacer"></div>

  <div class="system">
    {#if updates.waiting}
      <button class="sys" onclick={() => (updates.open = true)}>
        <span class="ico new"><Icon name="download" size={15} /></span>
        <span class="txt">{t('update.available', { version: updates.status?.latest ?? '' })}</span>
      </button>
    {/if}
    {#if vault?.initialized}
      <button class="sys" onclick={() => (canLock ? lock() : router.go({ name: 'vault' }))}
        title={canLock ? t('vault.lockNow') : t('nav.vault')}>
        <span class="ico" class:ok={!vault.locked}><Icon name={vault.locked ? 'vault' : 'shield'} size={15} /></span>
        <span class="txt">{vault.locked ? t('vault.stateLocked') : t('vault.stateOpen')}</span>
        {#if canLock}<span class="hint"><Icon name="vault" size={13} /></span>{/if}
      </button>
    {/if}
    <button class="sys" onclick={recheck} title={t('docker.recheck')}>
      <span class="ico" class:ok={docker?.running} class:bad={!docker?.running}>
        {#if checking}<span class="spin"></span>{:else}<Icon name="container" size={15} />{/if}
      </span>
      <span class="txt">{docker?.running ? t('docker.running') : docker?.installed ? t('docker.stopped') : t('docker.missing')}</span>
    </button>
    <button class="item settings" aria-current={router.section() === 'settings' ? 'page' : undefined} onclick={() => router.go({ name: 'settings' })}>
      <Icon name="settings" size={16} />
      <span>{t('nav.settings')}</span>
    </button>
    {#if isPortal}
      <button class="item" onclick={signOut}>
        <Icon name="logout" size={16} />
        <span>{t('portal.signOut')}</span>
      </button>
    {/if}
  </div>
</nav>

<style>
  .side { position: relative; display: flex; flex-direction: column; padding: 14px 10px 10px; background: var(--sidebar); backdrop-filter: blur(24px) saturate(1.4); -webkit-backdrop-filter: blur(24px) saturate(1.4); --wails-draggable: drag; }
  .side.mac { padding-top: 52px; }
  .brand { display: flex; align-items: center; gap: 9px; padding: 2px 8px 18px; font-weight: 650; font-size: 15px; letter-spacing: -0.02em; }
  ul { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: 1px; --wails-draggable: no-drag; }
  .item { width: 100%; display: flex; align-items: center; gap: 10px; height: 30px; padding: 0 9px; border-radius: 7px; border: 0; background: none; color: var(--ink-2); font-weight: 500; text-align: left; cursor: pointer; transition: background 120ms, color 120ms; }
  .item :global(svg) { color: var(--muted); transition: color 120ms; }
  .item:hover { background: var(--hover); color: var(--ink); }
  .item[aria-current='page'] { background: var(--press); color: var(--ink); }
  .item[aria-current='page'] :global(svg) { color: var(--ink); }
  .system { display: flex; flex-direction: column; gap: 1px; --wails-draggable: no-drag; padding-top: 10px; border-top: 1px solid var(--line); }
  .sys { display: flex; align-items: center; gap: 10px; height: 28px; padding: 0 9px; border: 0; border-radius: 7px; background: none; color: var(--muted); font-size: var(--step--1); text-align: left; cursor: pointer; }
  .sys:hover { background: var(--hover); color: var(--ink-2); }
  .ico { display: grid; place-items: center; width: 16px; color: var(--faint); }
  .ico.ok { color: var(--ok); }
  .ico.bad { color: var(--bad); }
  .ico.new { color: var(--info); }
  .txt { flex: 1; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .hint { opacity: 0; color: var(--muted); transition: opacity 120ms; }
  .sys:hover .hint { opacity: 1; }
  .settings { margin-top: 2px; }
  .spin { width: 12px; height: 12px; }

  /* Phones: one bar on top, icons only. Labels stay for screen readers. */
  @media (max-width: 760px) {
    .side, .side.mac { flex-direction: row; align-items: center; gap: 4px; padding: 8px 10px; overflow-x: auto; }
    .brand { padding: 0 8px 0 2px; }
    .brand span, .item span, .sys .txt, .hint { position: absolute; width: 1px; height: 1px; overflow: hidden; clip-path: inset(50%); white-space: nowrap; }
    ul, .system { flex-direction: row; gap: 2px; }
    .system { border-top: 0; padding-top: 0; }
    .item { width: 36px; height: 36px; justify-content: center; padding: 0; }
    .sys { height: 36px; padding: 0 10px; }
    .settings { margin-top: 0; }
  }
</style>
