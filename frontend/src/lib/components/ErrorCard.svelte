<script lang="ts">
  import type { Snippet } from 'svelte'
  import type { AppError } from '../api'
  import { t, tk, has } from '../i18n.svelte'
  import Icon from './Icon.svelte'

  let { error, actions, compact = false }: { error: AppError; actions?: Snippet; compact?: boolean } = $props()

  const code = $derived(has(`error.${error.code}.title`) ? error.code : 'UNKNOWN')
  const params = $derived(error.params ?? {})
  // Validation errors name the field and the rule that failed.
  const invalid = $derived(code === 'INVALID_INPUT' && params.reason && has(`invalid.${params.reason}`))
  const fieldName = $derived(params.field ? tk(`field.${params.field}`, {}, params.field) : '')
  const title = $derived(invalid ? tk(`invalid.${params.reason}`, { ...params, field: fieldName }) : tk(`error.${code}.title`, params))
  let showDetail = $state(false)
  const detail = $derived(error.detail || params.detail || '')
</script>

<div class="err" class:compact role="alert">
  <div class="icon"><Icon name="alert" size={18} /></div>
  <div class="content">
    <h3>{title}</h3>
    {#if invalid && params.hint && has(`invalidHint.${params.hint}`)}<p>{tk(`invalidHint.${params.hint}`, params)}</p>
    {:else if !invalid && has(`error.${code}.hint`)}<p>{tk(`error.${code}.hint`, params)}</p>{/if}
    {#if actions}<div class="actions">{@render actions()}</div>{/if}
    {#if detail}
      <button class="disclose" onclick={() => (showDetail = !showDetail)} aria-expanded={showDetail}>
        <Icon name={showDetail ? 'chevron-down' : 'chevron'} size={14} />{t('error.technical')}
      </button>
      {#if showDetail}<pre class="selectable">{detail}</pre>{/if}
    {/if}
  </div>
</div>

<style>
  .err { display: flex; gap: 12px; padding: 14px 16px; border-radius: var(--r-lg); background: var(--bad-soft); }
  .compact { padding: 12px 14px; }
  .icon { color: var(--bad); padding-top: 1px; }
  .content { flex: 1; min-width: 0; display: flex; flex-direction: column; gap: 6px; }
  h3 { font-size: var(--step-0); }
  p { color: var(--ink-2); }
  .actions { display: flex; flex-wrap: wrap; gap: 8px; margin-top: 6px; }
  .disclose { align-self: flex-start; display: inline-flex; align-items: center; gap: 4px; padding: 0; margin-top: 4px; border: 0; background: none; color: var(--muted); font-size: var(--step--1); cursor: pointer; }
  .disclose:hover { color: var(--ink); }
  pre { margin: 4px 0 0; padding: 10px 12px; border-radius: var(--r); background: var(--surface); font-family: var(--mono); font-size: 12px; white-space: pre-wrap; word-break: break-word; max-height: 220px; overflow: auto; }
</style>
