<script lang="ts">
  import { isPortal, chooseFile } from '../../lib/portal.svelte'
  import { onMount } from 'svelte'
  import { Projects, System, toAppError, type AppError, type EnvFile, type DotenvEntry } from '../../lib/api'
  import { t, tk } from '../../lib/i18n.svelte'
  import { toasts } from '../../lib/stores/toasts.svelte'
  import { parseDotenv, parseJSON, toDotenv, toJSON, validateRows, type EnvIssue, type EnvRow } from '../../lib/envtext'
  import KeyValueEditor from '../../lib/components/KeyValueEditor.svelte'
  import Segmented from '../../lib/components/Segmented.svelte'
  import ErrorCard from '../../lib/components/ErrorCard.svelte'
  import Icon from '../../lib/components/Icon.svelte'

  let { targetId }: { targetId: string } = $props()

  type Mode = 'table' | 'dotenv' | 'json'
  let mode = $state<Mode>('table')
  let rows = $state<EnvRow[]>([])
  let stored = $state<EnvRow[]>([])
  let text = $state('')
  let textIssue = $state<EnvIssue | null>(null)
  let saved = $state('')
  let busy = $state(false)
  let loading = $state(true)
  let err = $state<AppError | null>(null)
  let editor: KeyValueEditor | undefined = $state()

  const snapshot = (list: EnvRow[]) => JSON.stringify(list.filter((r) => r.key || r.value).map((r) => [r.key, r.value, r.secret, r.keep]))

  // In text modes, rows follow the text as long as it parses.
  const current = $derived.by((): EnvRow[] | null => {
    if (mode === 'table') return rows
    const p = mode === 'json' ? parseJSON(text, stored) : parseDotenv(text, stored)
    return p.ok ? p.rows : null
  })
  const issues = $derived(mode === 'table' ? validateRows(rows) : [])
  const dirty = $derived(current ? snapshot(current) !== saved : true)
  const canSave = $derived(dirty && !busy && current !== null && issues.length === 0)

  $effect(() => {
    if (mode === 'table') return
    const p = mode === 'json' ? parseJSON(text, stored) : parseDotenv(text, stored)
    textIssue = p.ok ? null : p.issue
  })

  async function load() {
    loading = true
    err = null
    try {
      const env = await Projects.Env(targetId)
      rows = [
        ...(env?.clear ?? []).map((c) => ({ key: c.key, value: c.value, secret: false, keep: false, hint: '' })),
        ...(env?.secrets ?? []).map((s) => ({ key: s.key, value: '', secret: true, keep: !!s.id, hint: s.hint })),
      ]
      stored = rows.filter((r) => r.keep)
      saved = snapshot(rows)
      if (mode !== 'table') text = mode === 'json' ? toJSON(rows) : toDotenv(rows)
    } catch (e) {
      err = toAppError(e)
    } finally {
      loading = false
    }
  }

  // .env files in a local project's folder, offered while the list is empty.
  let envFiles = $state<EnvFile[]>([])
  onMount(async () => {
    await load()
    if (isPortal) return
    try {
      envFiles = ((await Projects.EnvFiles(targetId)) ?? []).filter(Boolean) as EnvFile[]
    } catch {
      envFiles = []
    }
  })

  function switchMode(next: string) {
    const to = next as Mode
    if (to === mode) return
    if (mode !== 'table') {
      if (!current) return // keep the user in the editor until the text parses
      rows = current
    }
    if (to !== 'table') text = to === 'json' ? toJSON(rows) : toDotenv(rows)
    mode = to
  }

  async function save() {
    const list = current
    if (!list) return
    busy = true
    err = null
    try {
      const clean = list.filter((r) => r.key.trim())
      await Projects.SaveEnv(targetId, {
        clear: clean.filter((r) => !r.secret).map((r) => ({ key: r.key.trim(), value: r.value })),
        secrets: clean.filter((r) => r.secret).map((r) => ({ key: r.key.trim(), value: r.keep ? '' : r.value, keep: r.keep })),
      })
      await load()
      toasts.push(t('env.saved'))
    } catch (e) {
      err = toAppError(e)
    } finally {
      busy = false
    }
  }

  async function importFile(path = '') {
    try {
      let entries: DotenvEntry[]
      if (isPortal) {
        const f = await chooseFile(1 << 20)
        if (!f) return
        entries = ((await Projects.ParseDotenvText(f.text)) ?? []) as DotenvEntry[]
      } else {
        path ||= (await System.PickFile(t('env.importFile'))) ?? ''
        if (!path) return
        entries = ((await Projects.ParseDotenv(path)) ?? []) as DotenvEntry[]
      }
      if (mode !== 'table' && current) rows = current
      for (const e of entries) {
        const i = rows.findIndex((r) => r.key === e.key)
        const row = { key: e.key, value: e.value, secret: e.isSecret, keep: false, hint: '' }
        if (i >= 0) rows[i] = row
        else rows.push(row)
      }
      if (mode !== 'table') text = mode === 'json' ? toJSON(rows) : toDotenv(rows)
      toasts.push(t('env.imported', { n: entries.length }), 'info')
    } catch (e) {
      err = toAppError(e)
    }
  }

  function issueText(i: EnvIssue) {
    return tk(`envIssue.${i.kind}`, { ...i, key: 'key' in i ? i.key : '' })
  }

  function onKey(e: KeyboardEvent) {
    if ((e.metaKey || e.ctrlKey) && e.key === 's') {
      e.preventDefault()
      if (canSave) save()
    }
  }
</script>

<svelte:window onkeydown={onKey} />

<div class="section">
  <div class="toolbar">
    <Segmented label={t('env.mode')} value={mode} onchange={switchMode}
      options={[{ id: 'table', label: t('env.mode.table') }, { id: 'dotenv', label: '.env' }, { id: 'json', label: 'JSON' }]} />
    <span class="legend">
      <span title={t('env.kind.plainText')}><Icon name="unlocked" size={13} />{t('env.kind.plain')}</span>
      <span class="sec" title={t('env.kind.secretText')}><Icon name="vault" size={13} />{t('env.kind.secret')}</span>
    </span>
    <span class="spacer"></span>
    {#if mode === 'table'}
      <button class="btn sm" onclick={() => editor?.add(true)}><Icon name="vault" size={13} />{t('env.addSecret')}</button>
    {/if}
    <button class="btn sm" onclick={() => importFile()}><Icon name="upload" size={13} />{t('env.importFile')}</button>
  </div>

  {#if !loading && envFiles.length && !(current ?? rows).some((r) => r.key)}
    <div class="found">
      <span class="small muted">{t('env.foundFiles')}</span>
      {#each envFiles.slice(0, 4) as f (f.path)}
        <button class="btn sm" onclick={() => importFile(f.path)}><Icon name="file" size={13} /><span class="mono">{f.name}</span><span class="muted">{t('env.keysN', { n: f.keys })}</span></button>
      {/each}
    </div>
  {/if}

  {#if loading}
    <div class="skeleton" aria-hidden="true">
      {#each [0, 1, 2] as i (i)}<div class="skrow"><span class="sk" style="width: 22%"></span><span class="sk" style="width: {48 - i * 9}%"></span></div>{/each}
    </div>
  {:else if mode === 'table'}
    <KeyValueEditor bind:this={editor} bind:rows onreveal={isPortal ? undefined : (key) => Projects.RevealSecret(targetId, key)} />
  {:else}
    <div class="code" class:invalid={!!textIssue}>
      <textarea class="mono selectable" bind:value={text} spellcheck="false" autocomplete="off" wrap="off"
        rows={Math.min(24, Math.max(8, text.split('\n').length + 1))} aria-label={mode === 'json' ? 'JSON' : '.env'} aria-invalid={!!textIssue}></textarea>
    </div>
    <p class="small muted">{mode === 'json' ? t('env.jsonHelp') : t('env.dotenvHelp')}</p>
  {/if}

  {#if textIssue}
    <p class="field-error" role="alert"><Icon name="alert" size={14} />{issueText(textIssue)}</p>
  {:else if issues.length}
    <p class="field-error" role="alert"><Icon name="alert" size={14} />{issueText(issues[0])}{#if issues.length > 1}<span class="muted">{t('env.moreIssues', { n: issues.length - 1 })}</span>{/if}</p>
  {/if}
  {#if err}<ErrorCard error={err} compact />{/if}

  <div class="bar">
    <span class="small muted row"><Icon name="shield" size={14} />{dirty ? t('common.unsaved') : t('env.redeployNote')}</span>
    <span class="spacer"></span>
    <button class="btn" disabled={!dirty || busy} onclick={load}>{t('common.discard')}</button>
    <button class="btn primary" disabled={!canSave} onclick={save}>{#if busy}<span class="spin"></span>{/if}{t('common.save')}</button>
  </div>
</div>

<style>
  .legend { display: inline-flex; gap: 14px; margin-left: 10px; color: var(--muted); font-size: var(--step--1); }
  .legend > span { display: inline-flex; align-items: center; gap: 5px; cursor: help; }
  .legend .sec :global(svg) { color: color-mix(in srgb, var(--signal-line) 85%, var(--ink)); }
  .toolbar { display: flex; align-items: center; gap: 8px; }
  .found { display: flex; align-items: center; flex-wrap: wrap; gap: 8px; padding: 10px 12px; border-radius: var(--r-lg); background: var(--sunken); }
  .code { border: 1px solid var(--line-strong); border-radius: var(--r-lg); background: var(--surface); overflow: hidden; transition: border-color 140ms, box-shadow 140ms; }
  .code:focus-within { border-color: var(--focus); box-shadow: 0 0 0 3px color-mix(in srgb, var(--focus) 18%, transparent); }
  .code.invalid { border-color: var(--bad); }
  textarea { display: block; width: 100%; border: 0; background: transparent; padding: 12px 14px; font-size: 12.5px; line-height: 1.7; resize: vertical; tab-size: 2; color: var(--ink); }
  textarea:focus { outline: none; }
  .skeleton { border: 1px solid var(--line); border-radius: var(--r-lg); overflow: hidden; }
  .skrow { display: flex; gap: 24px; align-items: center; height: 38px; padding: 0 14px; border-top: 1px solid var(--line); }
  .skrow:first-child { border-top: 0; }
  .skrow .sk { height: 10px; }
  .field-error .muted { margin-left: 6px; }
  .bar { position: sticky; bottom: 0; display: flex; align-items: center; gap: 8px; padding: 12px 0; background: var(--bg); border-top: 1px solid var(--line); margin-top: 4px; }
</style>
