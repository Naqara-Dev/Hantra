<script lang="ts">
  import { t } from '../i18n.svelte'
  import { looksSecret, nameIssue, type EnvRow } from '../envtext'
  import Icon from './Icon.svelte'

  let {
    rows = $bindable([]),
    onreveal,
  }: { rows: EnvRow[]; onreveal?: (key: string) => Promise<string> } = $props()

  let table: HTMLDivElement | undefined = $state()

  export function add(secret = false) {
    rows.push({ key: '', value: '', secret, keep: false, hint: '' })
    queueMicrotask(() => {
      const inputs = table?.querySelectorAll<HTMLInputElement>('.k input')
      inputs?.[inputs.length - 1]?.focus()
    })
  }

  // Pasting a whole .env block into a name cell splits it into rows.
  function onPaste(e: ClipboardEvent, i: number) {
    const text = e.clipboardData?.getData('text') ?? ''
    if (!text.includes('=') || !text.includes('\n') && !/^[A-Za-z_]\w*=/.test(text.trim())) return
    const parsed = text
      .split(/\r?\n/)
      .map((l) => l.trim().replace(/^export\s+/, ''))
      .filter((l) => l && !l.startsWith('#') && l.includes('='))
      .map((l) => {
        const at = l.indexOf('=')
        let v = l.slice(at + 1).trim()
        if (v.length > 1 && ((v.startsWith('"') && v.endsWith('"')) || (v.startsWith("'") && v.endsWith("'")))) v = v.slice(1, -1)
        const k = l.slice(0, at).trim()
        return { key: k, value: v, secret: looksSecret(k), keep: false, hint: '' }
      })
    if (!parsed.length) return
    e.preventDefault()
    if (!rows[i].key && !rows[i].value) rows.splice(i, 1)
    for (const p of parsed) {
      const at = rows.findIndex((r) => r.key === p.key)
      if (at >= 0) rows[at] = p
      else rows.push(p)
    }
  }

  let timers = new Map<EnvRow, ReturnType<typeof setTimeout>>()
  async function reveal(r: EnvRow) {
    if (r.revealed !== undefined) {
      r.revealed = undefined
      return
    }
    if (!onreveal) return
    r.revealed = await onreveal(r.key)
    clearTimeout(timers.get(r))
    timers.set(r, setTimeout(() => (r.revealed = undefined), 15000))
  }

  function bad(r: EnvRow, i: number) {
    if (!r.key) return !!r.value
    return !!nameIssue(r.key) || rows.findIndex((x) => x.key === r.key) !== i
  }

  function toggleSecret(r: EnvRow) {
    if (r.keep) return
    r.secret = !r.secret
  }
</script>

<div class="table" bind:this={table} role="table" aria-label={t('project.tab.env')}>
  <div class="tr th" role="row">
    <span role="columnheader" class="lockcol"></span>
    <span role="columnheader">{t('env.name')}</span>
    <span role="columnheader">{t('env.value')}</span>
    <span role="columnheader"></span>
  </div>
  {#each rows as r, i (i)}
    <div class="tr" class:secret={r.secret} role="row">
      <span class="lockcol" role="cell">
        <button class="lock" class:on={r.secret} onclick={() => toggleSecret(r)} disabled={r.keep}
          title={r.secret ? t('env.markPlain') : t('env.markSecret')} aria-pressed={r.secret} aria-label={t('env.secret')}>
          <Icon name={r.secret ? 'vault' : 'unlocked'} size={14} />
        </button>
      </span>
      <span class="k" role="cell">
        <input
          class="cell mono"
          bind:value={r.key}
          placeholder="NAME"
          spellcheck="false"
          autocomplete="off"
          aria-label={t('env.name')}
          aria-invalid={bad(r, i)}
          onpaste={(e) => onPaste(e, i)}
          oninput={() => {
            r.key = r.key.toUpperCase().replace(/[\s-]/g, '_')
            if (!r.keep && r.value === '') r.secret = looksSecret(r.key)
          }}
        />
      </span>
      <span class="v" role="cell">
        {#if r.keep}
          <span class="stored">
            {#if r.revealed !== undefined}
              <code class="selectable reveal">{r.revealed}</code>
            {:else}
              <span class="dots" aria-hidden="true">••••••••</span><span class="hint mono">{r.hint}</span>
              <span class="faint small">{t('env.inVault')}</span>
            {/if}
          </span>
        {:else}
          <input class="cell mono" type={r.secret ? 'password' : 'text'} bind:value={r.value}
            placeholder={r.secret ? t('env.secretPlaceholder') : ''} autocomplete="off" spellcheck="false" aria-label={t('env.value')} />
        {/if}
      </span>
      <span class="acts" role="cell">
        {#if r.keep}
          {#if onreveal}
            <button class="btn ghost sm icon" onclick={() => reveal(r)} title={r.revealed !== undefined ? t('secret.hide') : t('secret.show')} aria-label={r.revealed !== undefined ? t('secret.hide') : t('secret.show')}>
              <Icon name={r.revealed !== undefined ? 'eye-off' : 'eye'} size={14} />
            </button>
          {/if}
          <button class="btn ghost sm" onclick={() => { r.keep = false; r.value = ''; r.revealed = undefined }}>{t('env.replace')}</button>
        {/if}
        <button class="btn ghost sm icon del" onclick={() => rows.splice(i, 1)} title={t('common.remove')} aria-label={t('common.remove')}><Icon name="trash" size={14} /></button>
      </span>
    </div>
  {/each}
  <button class="tr addrow" onclick={() => add(false)}>
    <span class="lockcol"><Icon name="plus" size={14} /></span>
    <span class="muted">{t('env.addVar')}</span>
  </button>
</div>

<style>
  .table { border: 1px solid var(--line); border-radius: var(--r-lg); background: var(--surface); overflow: hidden; }
  .tr { display: grid; grid-template-columns: 38px minmax(150px, 2fr) 4fr 124px; align-items: center; min-height: 38px; border-top: 1px solid var(--line); }
  .th { min-height: 32px; border-top: 0; background: var(--sunken); color: var(--muted); font-size: var(--step--2); font-weight: 500; }
  .th span { padding: 0 10px; }
  .th .lockcol { padding: 0; }
  .lockcol { display: grid; place-items: center; }
  .k, .v { min-width: 0; height: 100%; display: flex; align-items: center; border-left: 1px solid var(--line); }
  .cell { width: 100%; height: 100%; min-height: 37px; border: 0; background: transparent; padding: 0 10px; font-family: var(--mono); font-size: 12.5px; }
  .cell::placeholder { color: var(--faint); font-family: var(--font); }
  .cell:focus { outline: none; background: color-mix(in srgb, var(--focus) 6%, transparent); box-shadow: inset 0 0 0 1.5px color-mix(in srgb, var(--focus) 70%, transparent); }
  .cell[aria-invalid='true'] { color: var(--bad); box-shadow: inset 0 0 0 1.5px color-mix(in srgb, var(--bad) 55%, transparent); }
  .lock { display: grid; place-items: center; width: 24px; height: 24px; border-radius: 6px; border: 0; background: none; color: var(--faint); cursor: pointer; }
  .lock:hover:not(:disabled) { background: var(--hover); color: var(--ink-2); }
  .lock.on { color: color-mix(in srgb, var(--signal-line) 85%, var(--ink)); }
  .lock:disabled { cursor: default; }
  .stored { display: flex; align-items: center; gap: 8px; padding: 0 10px; min-width: 0; height: 100%; line-height: 1; }
  .stored > * { display: inline-flex; align-items: center; height: 16px; }
  .dots { color: var(--muted); letter-spacing: 1px; font-size: 12px; padding-bottom: 1px; }
  .hint { color: var(--ink-2); font-size: 12.5px; }
  .stored .faint { font-size: 12px; }
  .reveal { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font-size: 12.5px; }
  .acts { display: flex; align-items: center; justify-content: flex-end; gap: 2px; padding: 0 6px; }
  .del { opacity: 0; }
  .tr:hover .del, .del:focus-visible { opacity: 1; }
  .addrow { width: 100%; border: 0; border-top: 1px solid var(--line); background: none; text-align: left; cursor: pointer; color: var(--muted); font-size: var(--step--1); }
  .addrow:hover { background: var(--hover); }
  .addrow:hover span { color: var(--ink); }
  .table > .tr:nth-child(2) { border-top: 1px solid var(--line); }
</style>
