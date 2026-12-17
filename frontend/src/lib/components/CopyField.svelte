<script lang="ts">
  import { t } from '../i18n.svelte'
  import { toasts } from '../stores/toasts.svelte'
  import Icon from './Icon.svelte'
  let { value, wrap = false, label = '' }: { value: string; wrap?: boolean; label?: string } = $props()

  async function copy() {
    await navigator.clipboard.writeText(value)
    toasts.push(t('common.copied'))
  }
</script>

<div class="copy" class:wrap>
  <code class="selectable" aria-label={label || undefined}>{value}</code>
  <button class="btn sm" onclick={copy}><Icon name="copy" size={14} />{t('common.copy')}</button>
</div>

<style>
  .copy { display: flex; align-items: center; gap: 8px; padding: 6px 6px 6px 12px; border-radius: var(--r); background: var(--sunken); border: 1px solid var(--line); }
  code { flex: 1; min-width: 0; font-size: 12.5px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; color: var(--ink-2); }
  .wrap { align-items: flex-start; }
  .wrap code { white-space: pre-wrap; word-break: break-all; padding: 4px 0; }
</style>
