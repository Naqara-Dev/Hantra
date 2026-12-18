<script lang="ts">
  import { onMount } from 'svelte'
  import { System } from '../api'
  import type { Dir } from '../../../bindings/hantra/internal/folders/models'
  import { t } from '../i18n.svelte'
  import Icon from './Icon.svelte'

  // Type a path with completion, pick a suggested project, or browse.
  // Tab or a click on a plain folder opens it; Enter or a click on a
  // project picks it.
  let {
    id,
    busy = false,
    error = '',
    onpick,
  }: { id: string; busy?: boolean; error?: string; onpick: (path: string) => void } = $props()

  const sep = navigator.userAgent.includes('Win') ? '\\' : '/'
  let text = $state('')
  let items = $state<Dir[]>([])
  let suggestions = $state<Dir[]>([])
  let active = $state(-1)
  let input: HTMLInputElement | undefined = $state()
  let listEl: HTMLElement | undefined = $state()
  let seq = 0

  const shown = $derived(text.trim() ? items : suggestions)

  onMount(async () => {
    try {
      suggestions = ((await System.SuggestFolders()) ?? []).filter(Boolean) as Dir[]
    } catch {
      suggestions = []
    }
    input?.focus()
  })

  async function query(v: string) {
    const n = ++seq
    if (!v.trim()) {
      items = []
      active = -1
      return
    }
    let list: Dir[] = []
    try {
      list = ((await System.CompleteFolder(v)) ?? []).filter(Boolean) as Dir[]
    } catch {
      list = []
    }
    if (n !== seq) return
    items = list
    // Right after opening a folder nothing is highlighted, so Enter picks
    // the folder itself.
    active = endsWithSep(v) || !list.length ? -1 : 0
  }

  const endsWithSep = (v: string) => v.endsWith('/') || v.endsWith('\\')

  function open(d: Dir) {
    text = d.display + sep
    query(text)
    input?.focus()
  }

  function choose(d: Dir) {
    if (d.kind) {
      text = d.display
      onpick(d.path)
    } else open(d)
  }

  function submit() {
    if (active >= 0 && shown[active]) choose(shown[active])
    else if (text.trim()) onpick(text.trim())
  }

  function move(by: number) {
    if (!shown.length) return
    active = active < 0 ? (by > 0 ? 0 : shown.length - 1) : (active + by + shown.length) % shown.length
    listEl?.querySelectorAll('[role=option]')[active]?.scrollIntoView({ block: 'nearest' })
  }

  function onkey(e: KeyboardEvent) {
    if (e.key === 'ArrowDown') {
      e.preventDefault()
      move(1)
    } else if (e.key === 'ArrowUp') {
      e.preventDefault()
      move(-1)
    } else if (e.key === 'Tab' && !e.shiftKey && shown.length) {
      e.preventDefault()
      open(shown[active < 0 ? 0 : active])
    } else if (e.key === 'Enter') {
      e.preventDefault()
      submit()
    } else if (e.key === 'Escape' && active >= 0) {
      e.preventDefault()
      active = -1
    }
  }

  async function browse() {
    const p = await System.PickFolder(t('addProject.pickFolder'))
    if (p) {
      text = p
      onpick(p)
    }
  }
</script>

<div class="folder">
  <div class="row">
    <div class="box" class:invalid={!!error}>
      <Icon name="folder" size={16} />
      <input {id} bind:this={input} bind:value={text} oninput={() => query(text)} onkeydown={onkey}
        placeholder={'~' + sep + 'projects' + sep + 'my-app'} spellcheck="false" autocomplete="off" autocapitalize="off"
        role="combobox" aria-expanded={shown.length > 0} aria-controls="{id}-list" aria-autocomplete="list"
        aria-activedescendant={active >= 0 ? `${id}-opt-${active}` : undefined} aria-invalid={!!error} disabled={busy} />
      {#if busy}<span class="spin"></span>{/if}
    </div>
    <button class="btn" onclick={browse} disabled={busy}>{t('addProject.browse')}</button>
  </div>
  {#if error}<span class="error">{error}</span>{/if}

  {#if shown.length}
    {#if !text.trim()}<span class="label">{t('addProject.recentFolders')}</span>{/if}
    <ul class="list" id="{id}-list" role="listbox" bind:this={listEl} aria-label={t('addProject.folder')}>
      {#each shown as d, i (d.path)}
        <li id="{id}-opt-{i}" role="option" aria-selected={i === active}>
          <button tabindex="-1" onclick={() => choose(d)} onmouseenter={() => (active = i)} disabled={busy}>
            <Icon name={d.kind === 'git' ? 'branch' : d.kind ? 'box' : 'folder'} size={15} />
            <span class="name">{d.name}</span>
            {#if !text.trim()}<span class="where mono">{d.display.slice(0, d.display.length - d.name.length - 1)}</span>{/if}
            <span class="spacer"></span>
            {#if !d.kind}<Icon name="chevron" size={13} />{/if}
          </button>
        </li>
      {/each}
    </ul>
    <span class="keys small muted">{t('addProject.folderKeys')}</span>
  {:else if text.trim() && !busy}
    <span class="keys small muted">{t('addProject.folderEnter')}</span>
  {/if}
</div>

<style>
  .folder { display: flex; flex-direction: column; gap: 8px; }
  .box { flex: 1; min-width: 0; display: flex; align-items: center; gap: 9px; height: 38px; padding: 0 12px; border-radius: var(--r); border: 1px solid var(--line-strong); background: var(--surface); color: var(--muted); transition: border-color 140ms, box-shadow 140ms; }
  .box:focus-within { border-color: var(--focus); box-shadow: 0 0 0 3px color-mix(in srgb, var(--focus) 20%, transparent); }
  .box.invalid { border-color: var(--bad); box-shadow: 0 0 0 3px var(--bad-soft); }
  .box input { flex: 1; min-width: 0; height: 100%; border: 0; background: none; color: var(--ink); font-family: var(--mono); font-size: 13px; }
  .box input:focus { outline: none; }
  .box input::placeholder { color: var(--faint); }
  .row .btn { height: 38px; }
  .label { font-size: var(--step--1); color: var(--muted); margin-top: 4px; }
  .list { list-style: none; margin: 0; padding: 4px; border: 1px solid var(--line); border-radius: var(--r-lg); max-height: 300px; overflow-y: auto; }
  .list button { width: 100%; display: flex; align-items: center; gap: 10px; padding: 7px 10px; border: 0; border-radius: var(--r-sm); background: none; color: var(--ink-2); font: inherit; text-align: left; cursor: pointer; }
  .list [aria-selected='true'] button { background: var(--hover); color: var(--ink); }
  .name { font-weight: 500; color: var(--ink); white-space: nowrap; }
  .where { font-size: 12px; color: var(--muted); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; min-width: 0; }
  .list :global(svg) { flex: none; color: var(--muted); }
  .error { font-size: 12.5px; color: var(--bad); }
  .keys { font-size: 12px; }
</style>
