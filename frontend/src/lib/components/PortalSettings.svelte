<script lang="ts">
  import { onMount } from 'svelte'
  import { System, toAppError, type AppError } from '../api'
  import type { Status as PortalStatus } from '../../../bindings/hantra/internal/portal/models'
  import { t, i18n, fmtRelative, fmtDate } from '../i18n.svelte'
  import { toasts } from '../stores/toasts.svelte'
  import Segmented from './Segmented.svelte'
  import SecretInput from './SecretInput.svelte'
  import CopyField from './CopyField.svelte'
  import ErrorCard from './ErrorCard.svelte'
  import Icon from './Icon.svelte'

  let st = $state<PortalStatus | null>(null)
  let err = $state<AppError | null>(null)
  let busy = $state(false)
  // Choosing a reach before a password exists asks for the password first.
  let pending = $state<'' | 'local' | 'network'>('')
  let changing = $state(false)
  let pw = $state('')
  let pw2 = $state('')
  let port = $state('7420')
  let hosts = $state('')

  const mode = $derived(st?.enabled ? st.reach : 'off')
  const askPassword = $derived(!!pending || changing)
  const pwProblem = $derived(
    pw.length > 0 && [...pw].length < 10 ? t('portal.pwShort') : pw2.length > 0 && pw !== pw2 ? t('portal.pwDifferent') : '',
  )
  const statusErr = $derived<AppError | null>(st?.error ? { code: st.error, params: { port: String(st.port) }, detail: '' } : null)

  async function load() {
    st = await System.PortalStatus()
    if (st) {
      port = String(st.port)
      hosts = st.hosts
    }
  }
  onMount(() => {
    load()
    const id = setInterval(load, 15000)
    return () => clearInterval(id)
  })

  async function apply(enabled: boolean, reach: string) {
    busy = true
    err = null
    try {
      st = await System.SetPortal({ enabled, reach, port: Number(port), hosts })
    } catch (e) {
      err = toAppError(e)
      await load()
    } finally {
      busy = false
    }
  }

  function choose(v: string) {
    if (v === 'off') {
      pending = ''
      return apply(false, st?.reach ?? 'local')
    }
    if (!st?.hasPassword) {
      pending = v as 'local' | 'network'
      return
    }
    return apply(true, v)
  }

  async function savePassword() {
    if (pwProblem || !pw || pw !== pw2) return
    busy = true
    err = null
    try {
      await System.SetPortalPassword(pw)
      pw = pw2 = ''
      changing = false
      toasts.push(t('portal.pwSaved'))
      const next = pending
      pending = ''
      if (next) await apply(true, next)
      else await load()
    } catch (e) {
      err = toAppError(e)
    } finally {
      busy = false
    }
  }

  async function signOutAll() {
    await System.PortalSignOutAll()
    toasts.push(t('portal.signedOutAll'))
    await load()
  }
</script>

{#if st}
  <div class="section">
    <div class="setting">
      <div><h2>{t('portal.title')}</h2><p class="small muted">{t('portal.text')}</p></div>
      <Segmented label={t('portal.title')} value={pending || mode} onchange={choose}
        options={[{ id: 'off', label: t('portal.off') }, { id: 'local', label: t('portal.local') }, { id: 'network', label: t('portal.network') }]} />
    </div>

    {#if askPassword}
      <div class="pw">
        <p class="small muted">{t(st.hasPassword ? 'portal.pwChangeText' : 'portal.pwText')}</p>
        <div class="pw-row">
          <SecretInput bind:value={pw} placeholder={t('portal.password')} autofocus />
          <SecretInput bind:value={pw2} placeholder={t('portal.passwordAgain')} onenter={savePassword} />
          <button class="btn primary" onclick={savePassword} disabled={busy || !pw || pw !== pw2 || !!pwProblem}>
            {#if busy}<span class="spin"></span>{/if}{t('portal.pwSave')}
          </button>
          <button class="btn ghost" onclick={() => ((pending = ''), (changing = false), (pw = pw2 = ''))}>{t('common.cancel')}</button>
        </div>
        {#if pwProblem}<p class="small bad">{pwProblem}</p>{/if}
      </div>
    {/if}

    {#if st.running}
      <div class="open">
        <span class="small muted">{t('portal.openAt')}</span>
        {#each st.urls ?? [] as u (u)}<CopyField value={u} />{/each}
        {#if st.fingerprint}
          <p class="small muted fp" title={t('portal.fingerprintText')}>
            <Icon name="fingerprint" size={13} />{t('portal.fingerprint')} <code class="selectable">{st.fingerprint}</code>
          </p>
        {/if}
        <p class="small muted">
          {st.reach === 'network' ? t('portal.networkTip') : t('portal.localTip')}
          <a href={`https://github.com/Naqara-Dev/Hantra/blob/main/docs/${i18n.locale === 'id' ? 'id' : 'en'}/portal.md`} target="_blank" rel="noreferrer">{t('portal.howTo')}</a>
        </p>
      </div>
    {/if}

    {#if statusErr && !err}<ErrorCard error={statusErr} compact />{/if}
    {#if err}<ErrorCard error={err} compact />{/if}

    {#if st.hasPassword && !askPassword}
      <details class="more">
        <summary class="small">{t('portal.more')}</summary>
        <div class="grid">
          <label class="small muted" for="portal-port">{t('portal.port')}</label>
          <input id="portal-port" class="input mono" inputmode="numeric" bind:value={port} onchange={() => st?.enabled && apply(true, st.reach)} />
          <label class="small muted" for="portal-hosts">{t('portal.hosts')}</label>
          <input id="portal-hosts" class="input mono" placeholder="hantra.example.com" bind:value={hosts} onchange={() => st?.enabled && apply(true, st.reach)} />
          <span></span>
          <button class="btn sm fit" onclick={() => (changing = true)}>{t('portal.pwChange')}</button>
        </div>
      </details>
    {/if}

    {#if st.sessions?.length}
      <div class="sessions">
        <div class="row">
          <span class="small muted">{t('portal.devices')}</span>
          <span class="spacer"></span>
          <button class="btn sm" onclick={signOutAll}><Icon name="logout" size={13} />{t('portal.signOutAll')}</button>
        </div>
        <ul>
          {#each st.sessions ?? [] as s (s.id)}
            <li>
              <Icon name={/iPhone|Android/.test(s.agent) ? 'phone' : 'laptop'} size={15} />
              <span>{s.agent}</span>
              <span class="mono small muted">{s.ip}</span>
              <span class="spacer"></span>
              <span class="small muted" title={fmtDate(s.seen)}>{fmtRelative(s.seen)}</span>
            </li>
          {/each}
        </ul>
      </div>
    {/if}
  </div>
{/if}

<style>
  .setting { display: flex; align-items: center; gap: 24px; padding: 6px 0; }
  .setting > div { flex: 1; display: flex; flex-direction: column; gap: 2px; }
  .setting h2 { font-size: var(--step-0); }
  .pw, .open, .sessions { display: flex; flex-direction: column; gap: 8px; }
  .pw-row { display: grid; grid-template-columns: 1fr 1fr auto auto; gap: 8px; }
  .fp { display: flex; align-items: center; gap: 6px; flex-wrap: wrap; }
  .fp code { font-size: 11.5px; word-break: break-all; }
  .more summary { cursor: pointer; color: var(--ink-2); width: fit-content; }
  .grid { display: grid; grid-template-columns: 150px minmax(0, 320px); align-items: center; gap: 8px 14px; margin-top: 10px; }
  .fit { width: fit-content; }
  ul { list-style: none; margin: 0; padding: 0; border-top: 1px solid var(--line); }
  li { display: flex; align-items: center; gap: 10px; padding: 9px 2px; border-bottom: 1px solid var(--line); color: var(--ink-2); }
  li :global(svg) { color: var(--muted); }
  .bad { color: var(--bad); }
  a { color: var(--ink); }
  @media (max-width: 760px) {
    .pw-row { grid-template-columns: 1fr; }
  }
</style>
