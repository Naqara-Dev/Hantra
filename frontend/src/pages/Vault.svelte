<script lang="ts">
  import { isPortal } from '../lib/portal.svelte'
  import { onMount } from 'svelte'
  import { Vault, toAppError, type AppError, type VaultEntry } from '../lib/api'
  import { app } from '../lib/stores/app.svelte'
  import { router } from '../lib/stores/router.svelte'
  import { toasts } from '../lib/stores/toasts.svelte'
  import { t, tk, fmtRelative, fmtDate } from '../lib/i18n.svelte'
  import Icon from '../lib/components/Icon.svelte'
  import Dialog from '../lib/components/Dialog.svelte'
  import Field from '../lib/components/Field.svelte'
  import SecretInput from '../lib/components/SecretInput.svelte'
  import ErrorCard from '../lib/components/ErrorCard.svelte'

  let entries = $state<VaultEntry[]>([])
  let revealed = $state<Record<string, string>>({})
  let passOpen = $state(false)
  let keychainOpen = $state(false)
  let current = $state('')
  let next1 = $state('')
  let next2 = $state('')
  let err = $state<AppError | null>(null)
  let busy = $state(false)
  let filter = $state('')

  const st = $derived(app.status?.vault)

  async function load() {
    entries = ((await Vault.Entries()) ?? []) as VaultEntry[]
  }
  onMount(load)

  async function reveal(e: VaultEntry) {
    if (revealed[e.id] !== undefined) {
      delete revealed[e.id]
      return
    }
    try {
      revealed[e.id] = await Vault.Reveal(e.id)
      setTimeout(() => delete revealed[e.id], 15000)
    } catch (x) {
      err = toAppError(x)
    }
  }

  async function copy(e: VaultEntry) {
    const v = revealed[e.id] ?? (await Vault.Reveal(e.id))
    await navigator.clipboard.writeText(v)
    toasts.push(t('vault.copied'))
    setTimeout(() => navigator.clipboard.writeText('').catch(() => {}), 30000)
  }

  async function savePassphrase() {
    err = null
    if (next1 !== next2) {
      err = { code: 'PASSPHRASE_MISMATCH', params: {}, detail: '' }
      return
    }
    busy = true
    try {
      await Vault.SetPassphrase(current, next1)
      current = next1 = next2 = ''
      passOpen = false
      await app.refresh()
      toasts.push(t('vault.passphraseSaved'))
    } catch (e) {
      err = toAppError(e)
    } finally {
      busy = false
    }
  }

  async function useKeychain() {
    err = null
    busy = true
    try {
      await Vault.UseKeychain(current)
      current = ''
      keychainOpen = false
      await app.refresh()
      toasts.push(t('vault.keychainSaved'))
    } catch (e) {
      err = toAppError(e)
    } finally {
      busy = false
    }
  }

  async function setAutoLock(e: Event) {
    await Vault.SetAutoLock(Number((e.target as HTMLSelectElement).value))
    await app.refresh()
  }

  async function lock() {
    await Vault.Lock()
    await app.refresh()
  }

  const groups = $derived.by(() => {
    const q = filter.toLowerCase()
    const f = entries.filter((e) => !q || e.name.toLowerCase().includes(q) || e.ownerName.toLowerCase().includes(q))
    return (['project', 'server', 'git'] as const).map((g) => ({ id: g, items: f.filter((e) => e.group === g) }))
  })

  function open(e: VaultEntry) {
    if (e.group === 'project' && e.ownerId) router.go({ name: 'project', id: e.ownerId, tab: 'env' })
    if (e.group === 'server' && e.ownerId) router.go({ name: 'server', id: e.ownerId })
    if (e.group === 'git') router.go({ name: 'settings' })
  }
</script>

<div class="page">
  <header class="page-head">
    <div class="titles"><h1>{t('vault.title')}</h1><p>{t('vault.subtitle')}</p></div>
    {#if st && !st.locked}<button class="btn" onclick={lock}><Icon name="vault" size={15} />{t('vault.lockNow')}</button>{/if}
  </header>

  {#if st}
    <div class="hero">
      <div class="mark"><Icon name="shield" size={19} /></div>
      <div class="stack copy">
        <h2>{st.mode === 'passphrase' ? t('vault.heroPassphrase') : t('vault.heroKeychain')}</h2>
        <p>{t('vault.heroText')}</p>
        <div class="meta small">
          <span><strong>{st.itemCount}</strong> {t('vault.items')}</span>
          <span>AES-256-GCM</span>
          {#if st.mode === 'passphrase'}<span>Argon2id</span>{/if}
        </div>
      </div>
      <div class="actions">
        {#if st.mode === 'passphrase'}
          <label class="small muted autolock">
            {t('vault.autoLock')}
            <select class="select" value={String(st.autoLockMinutes)} onchange={setAutoLock}>
              {#each [5, 15, 30, 60, 240, 0] as m (m)}<option value={String(m)}>{m ? t('vault.minutes', { n: m }) : t('vault.never')}</option>{/each}
            </select>
          </label>
          <button class="btn sm" onclick={() => { err = null; passOpen = true }}>{t('vault.changePassphrase')}</button>
          <button class="btn sm ghost" onclick={() => { err = null; keychainOpen = true }}>{t('vault.switchKeychain')}</button>
        {:else}
          <button class="btn sm" onclick={() => { err = null; passOpen = true }}>{t('vault.addPassphrase')}</button>
        {/if}
      </div>
    </div>
  {/if}

  <div class="section">
    <div class="row">
      <input class="input search" placeholder={t('vault.search')} bind:value={filter} aria-label={t('vault.search')} />
    </div>
    {#if err && !passOpen && !keychainOpen}<ErrorCard error={err} compact />{/if}
    {#each groups as g (g.id)}
      {#if g.items.length}
        <div class="group">
          <h3>{tk('vault.group.' + g.id)}</h3>
          <div class="list">
            {#each g.items as e (e.id)}
              <div class="item">
                <Icon name={e.group === 'server' ? 'key' : e.group === 'git' ? 'branch' : 'vault'} size={16} />
                <div class="name">
                  <span class="mono">{e.group === 'project' ? e.name : tk('vault.kind.' + e.kind)}</span>
                  <button class="owner small" onclick={() => open(e)}>{e.ownerName || t('common.unknown')}</button>
                </div>
                <div class="val">
                  {#if revealed[e.id] !== undefined}
                    <code class="selectable">{revealed[e.id]}</code>
                  {:else}
                    <span class="hint mono small">{e.hint || '••••'}</span>
                  {/if}
                </div>
                <span class="small muted when" title={fmtDate(e.updatedAt)}>{fmtRelative(e.updatedAt)}</span>
                <div class="acts">
                  {#if isPortal}
                    <span class="small muted never" title={t('portal.revealHere')}>{t('vault.keyHidden')}</span>
                  {:else if e.kind === 'env_secret' || e.kind === 'git_token'}
                    <button class="btn ghost icon sm" onclick={() => reveal(e)} aria-label={revealed[e.id] !== undefined ? t('secret.hide') : t('secret.show')}><Icon name={revealed[e.id] !== undefined ? 'eye-off' : 'eye'} size={15} /></button>
                    <button class="btn ghost icon sm" onclick={() => copy(e)} aria-label={t('common.copy')}><Icon name="copy" size={15} /></button>
                  {:else}
                    <span class="small muted never" title={t('vault.keyNeverShown')}>{t('vault.keyHidden')}</span>
                  {/if}
                </div>
              </div>
            {/each}
          </div>
        </div>
      {/if}
    {/each}
    {#if !entries.length}<p class="muted">{t('vault.empty')}</p>{/if}
  </div>
</div>

<Dialog bind:open={passOpen} title={st?.mode === 'passphrase' ? t('vault.changePassphrase') : t('vault.addPassphrase')}>
  <p class="muted">{t('vault.passphraseExplain')}</p>
  {#if st?.mode === 'passphrase'}
    <Field label={t('vault.currentPassphrase')} id="v-cur"><SecretInput id="v-cur" bind:value={current} /></Field>
  {/if}
  <Field label={t('vault.passphrase')} hint={t('vault.passphraseMin')} id="v-n1"
    error={next1.length > 0 && next1.length < 8 ? t('vault.passphraseMore', { n: 8 - next1.length }) : ''}><SecretInput id="v-n1" bind:value={next1} /></Field>
  <Field label={t('vault.passphraseAgain')} id="v-n2"
    error={next2.length >= next1.length && next2.length > 0 && next1 !== next2 ? t('vault.passphraseNoMatch') : ''}><SecretInput id="v-n2" bind:value={next2} onenter={savePassphrase} /></Field>
  <p class="small muted">{t('vault.passphraseWarning')}</p>
  {#if err}<ErrorCard error={err} compact />{/if}
  {#snippet actions()}
    <button class="btn" onclick={() => (passOpen = false)}>{t('common.cancel')}</button>
    <button class="btn primary" onclick={savePassphrase} disabled={busy || next1.length < 8 || next1 !== next2}>{t('common.save')}</button>
  {/snippet}
</Dialog>

<Dialog bind:open={keychainOpen} title={t('vault.switchKeychain')}>
  <p class="muted">{t('vault.switchKeychainText')}</p>
  <Field label={t('vault.currentPassphrase')} id="v-cur2"><SecretInput id="v-cur2" bind:value={current} onenter={useKeychain} /></Field>
  {#if err}<ErrorCard error={err} compact />{/if}
  {#snippet actions()}
    <button class="btn" onclick={() => (keychainOpen = false)}>{t('common.cancel')}</button>
    <button class="btn primary" onclick={useKeychain} disabled={busy || !current}>{t('vault.switchKeychain')}</button>
  {/snippet}
</Dialog>

<style>
  .hero { display: grid; grid-template-columns: auto 1fr auto; gap: 16px; align-items: start; padding: 4px 0 26px; border-bottom: 1px solid var(--line); margin-bottom: 26px; }
  .mark { width: 36px; height: 36px; border-radius: 10px; display: grid; place-items: center; background: color-mix(in srgb, var(--ok) 12%, transparent); color: var(--ok); }
  .copy { gap: 4px; }
  .copy h2 { font-size: var(--step-1); }
  .copy p { color: var(--ink-2); max-width: 58ch; }
  .meta { display: flex; gap: 18px; color: var(--muted); margin-top: 6px; }
  .meta strong { color: var(--ink); }
  .actions { display: flex; flex-direction: column; gap: 8px; align-items: flex-end; }
  .autolock { display: flex; flex-direction: column; gap: 4px; }
  .search { max-width: 320px; }
  .group { display: flex; flex-direction: column; gap: 10px; margin-top: 10px; }
  .group h3 { font-size: var(--step-0); color: var(--ink-2); }
  .item { display: grid; grid-template-columns: 18px minmax(180px, 1fr) 1.2fr 130px 90px; gap: 14px; align-items: center; padding: 11px 14px; color: var(--muted); }
  .name { display: flex; flex-direction: column; min-width: 0; color: var(--ink); }
  .name .mono { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .owner { align-self: flex-start; border: 0; background: none; padding: 0; color: var(--muted); cursor: pointer; text-decoration: underline; text-decoration-color: var(--line-strong); text-underline-offset: 3px; }
  .owner:hover { color: var(--ink); }
  .val { min-width: 0; }
  .val code { display: block; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; color: var(--ink); font-size: 12.5px; }
  .hint { color: var(--ink-2); }
  .acts { display: flex; justify-content: flex-end; }
  .never { white-space: nowrap; }
</style>
