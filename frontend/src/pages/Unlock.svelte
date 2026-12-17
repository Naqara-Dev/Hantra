<script lang="ts">
  import { Vault, toAppError, type AppError } from '../lib/api'
  import { app } from '../lib/stores/app.svelte'
  import { t } from '../lib/i18n.svelte'
  import SecretInput from '../lib/components/SecretInput.svelte'
  import Icon from '../lib/components/Icon.svelte'
  import ErrorCard from '../lib/components/ErrorCard.svelte'

  let pass = $state('')
  let err = $state<AppError | null>(null)
  let busy = $state(false)

  async function unlock() {
    if (!pass) return
    busy = true
    err = null
    try {
      await Vault.Unlock(pass)
      pass = ''
      await app.refresh()
    } catch (e) {
      err = toAppError(e)
    } finally {
      busy = false
    }
  }
</script>

<div class="lock" role="dialog" aria-modal="true" aria-labelledby="unlock-title">
  <div class="drag" aria-hidden="true"></div>
  <div class="card">
    <div class="mark"><Icon name="vault" size={26} stroke={1.5} /></div>
    <h1 id="unlock-title">{t('unlock.title')}</h1>
    <p>{t('unlock.text')}</p>
    <SecretInput bind:value={pass} placeholder={t('vault.passphrase')} autofocus onenter={unlock} />
    {#if err}<ErrorCard error={err} compact />{/if}
    <button class="btn primary lg" onclick={unlock} disabled={busy || !pass}>
      {#if busy}<span class="spin"></span>{/if}{t('unlock.action')}
    </button>
  </div>
</div>

<style>
  .lock { position: fixed; inset: 0; z-index: 40; display: grid; place-items: center; background: color-mix(in srgb, var(--bg) 86%, transparent); backdrop-filter: blur(14px); -webkit-backdrop-filter: blur(14px); }
  .drag { position: absolute; inset: 0 0 auto 0; height: 36px; --wails-draggable: drag; }
  .card { width: 380px; display: flex; flex-direction: column; gap: 14px; padding: 32px; border-radius: var(--r-xl); background: var(--surface); border: 1px solid var(--line); box-shadow: var(--shadow-pop); }
  .mark { width: 52px; height: 52px; border-radius: 14px; display: grid; place-items: center; background: var(--signal); color: var(--signal-ink); }
  h1 { font-size: var(--step-2); margin-top: 4px; }
  p { color: var(--ink-2); }
</style>
