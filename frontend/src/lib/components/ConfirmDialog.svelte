<script lang="ts">
  import type { Snippet } from 'svelte'
  import { t } from '../i18n.svelte'
  import Dialog from './Dialog.svelte'

  let {
    open = $bindable(false),
    title,
    confirmLabel,
    danger = false,
    requireText = '',
    busy = false,
    children,
    onconfirm,
    oncancel,
  }: {
    open?: boolean
    title: string
    confirmLabel: string
    danger?: boolean
    requireText?: string
    busy?: boolean
    children?: Snippet
    onconfirm: () => void | Promise<void>
    /** Called when the dialog closes without confirming. */
    oncancel?: () => void
  } = $props()

  let typed = $state('')
  $effect(() => {
    if (open) typed = ''
  })
  const ok = $derived(!requireText || typed.trim() === requireText)
</script>

<Dialog bind:open {title} width={460} onclose={oncancel}>
  {#if children}{@render children()}{/if}
  {#if requireText}
    <label class="stack confirm">
      <span class="small muted">{t('confirm.typeName', { name: requireText })}</span>
      <input class="input mono" bind:value={typed} autocomplete="off" spellcheck="false" />
    </label>
  {/if}
  {#snippet actions()}
    <button class="btn" onclick={() => { open = false; oncancel?.() }}>{t('common.cancel')}</button>
    <button class="btn {danger ? 'danger solid' : 'primary'}" disabled={!ok || busy} onclick={onconfirm}>{confirmLabel}</button>
  {/snippet}
</Dialog>

<style>
  .confirm { gap: 6px; }
</style>
