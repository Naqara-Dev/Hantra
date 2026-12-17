<script lang="ts">
  import { toAppError, type AppError } from '../lib/api'
  import { t } from '../lib/i18n.svelte'
  import { signIn, portalState } from '../lib/portal.svelte'
  import SecretInput from '../lib/components/SecretInput.svelte'
  import ErrorCard from '../lib/components/ErrorCard.svelte'
  import Logo from '../lib/components/Logo.svelte'

  let { onsignedin }: { onsignedin: () => void } = $props()

  let pass = $state('')
  let err = $state<AppError | null>(null)
  let busy = $state(false)

  async function submit() {
    if (!pass || busy) return
    busy = true
    err = null
    try {
      await signIn(pass)
      pass = ''
      onsignedin()
    } catch (e) {
      err = toAppError(e)
    } finally {
      busy = false
    }
  }
</script>

<main class="login">
  <form class="card" onsubmit={(e) => (e.preventDefault(), submit())} aria-labelledby="login-title">
    <Logo size={30} />
    <h1 id="login-title">{t('portal.signInTitle')}</h1>
    <p>{t('portal.signInText')}</p>
    <SecretInput bind:value={pass} placeholder={t('portal.password')} autofocus onenter={submit} />
    {#if err}<ErrorCard error={err} compact />{/if}
    {#if portalState.offline}<p class="off">{t('portal.offline')}</p>{/if}
    <button class="btn primary lg" type="submit" disabled={busy || !pass}>
      {#if busy}<span class="spin"></span>{/if}{t('portal.signIn')}
    </button>
  </form>
  <p class="host">{location.host}</p>
</main>

<style>
  .login { min-height: 100%; display: grid; place-items: center; align-content: center; gap: 18px; padding: 24px; background: var(--bg); }
  .card { width: min(380px, 100%); display: flex; flex-direction: column; gap: 14px; padding: 32px; border-radius: var(--r-xl); background: var(--surface); border: 1px solid var(--line); }
  h1 { font-size: var(--step-2); margin-top: 6px; }
  p { color: var(--ink-2); }
  .off { color: var(--bad); font-size: var(--step--1); }
  .host { color: var(--muted); font-family: var(--mono); font-size: var(--step--1); }
</style>
