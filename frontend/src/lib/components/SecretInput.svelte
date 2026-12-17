<script lang="ts">
  import { t } from '../i18n.svelte'
  import Icon from './Icon.svelte'

  let {
    value = $bindable(''),
    placeholder = '',
    id,
    autofocus = false,
    onenter,
  }: { value?: string; placeholder?: string; id?: string; autofocus?: boolean; onenter?: () => void } = $props()

  let shown = $state(false)
  let timer: ReturnType<typeof setTimeout> | undefined

  function toggle() {
    shown = !shown
    clearTimeout(timer)
    if (shown) timer = setTimeout(() => (shown = false), 10000)
  }
</script>

<div class="secret">
  <!-- svelte-ignore a11y_autofocus -->
  <input
    {id}
    class="input mono"
    type={shown ? 'text' : 'password'}
    bind:value
    {placeholder}
    {autofocus}
    autocomplete="off"
    spellcheck="false"
    onkeydown={(e) => e.key === 'Enter' && onenter?.()}
  />
  <button type="button" class="btn ghost icon sm" onclick={toggle} aria-label={shown ? t('secret.hide') : t('secret.show')} title={shown ? t('secret.hide') : t('secret.show')}>
    <Icon name={shown ? 'eye-off' : 'eye'} size={15} />
  </button>
</div>

<style>
  .secret { position: relative; display: flex; align-items: center; }
  .secret .input { padding-right: 38px; }
  .secret button { position: absolute; right: 4px; color: var(--muted); }
</style>
