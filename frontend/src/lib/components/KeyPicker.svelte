<script lang="ts">
  import { onMount } from 'svelte'
  import { isPortal, chooseFile } from '../portal.svelte'
  import { System, toAppError, type AppError } from '../api'
  import type { LocalKey } from '../../../bindings/hantra/internal/sshx/models'
  import { t } from '../i18n.svelte'
  import Icon from './Icon.svelte'

  // A private key from this computer: picked from ~/.ssh, typed as a path,
  // browsed for, or pasted. Only one of path or data is ever sent.
  let {
    path = $bindable(''),
    data = $bindable(''),
    encrypted = $bindable(false),
    ready = $bindable(false),
    id,
    error = '',
    onerror,
  }: { path?: string; data?: string; encrypted?: boolean; ready?: boolean; id: string; error?: string; onerror?: (e: AppError) => void } = $props()

  let keys = $state<LocalKey[]>([])
  let paste = $state(isPortal)
  let fileName = $state('')

  onMount(async () => {
    if (isPortal) return
    try {
      keys = ((await System.LocalKeys()) ?? []).filter(Boolean) as LocalKey[]
      if (!path && !data && keys.length) choose(keys[0])
    } catch {
      keys = []
    }
  })

  function choose(k: LocalKey) {
    path = k.path
    data = ''
    encrypted = k.encrypted
  }

  function typed(v: string) {
    path = v
    data = ''
    encrypted = keys.find((k) => k.path === v.trim())?.encrypted ?? false
  }

  async function browse() {
    if (isPortal) {
      try {
        const f = await chooseFile(64 * 1024)
        if (f) {
          data = f.text
          fileName = f.name
          path = ''
          encrypted = false
        }
      } catch (e) {
        onerror?.(toAppError(e))
      }
      return
    }
    const p = await System.PickFile(t('addServer.pickKey'))
    if (p) typed(p)
  }

  function setMode(toPaste: boolean) {
    paste = toPaste
    path = ''
    data = ''
    fileName = ''
    encrypted = false
    if (!toPaste && keys.length) choose(keys[0])
  }

  function clearData() {
    data = ''
    fileName = ''
  }

  const looksPrivate = (s: string) => /-----BEGIN [A-Z ]*PRIVATE KEY-----[\s\S]+-----END [A-Z ]*PRIVATE KEY-----/.test(s)
  const looksPublic = (s: string) => /^\s*(ssh-|ecdsa-|sk-)[a-z0-9@.-]+ AAAA/.test(s)
  const pasteIssue = $derived(!data.trim() || looksPrivate(data) ? '' : looksPublic(data) ? t('keyPick.isPublic') : t('keyPick.notKey'))
  const loaded = $derived(!!fileName || looksPrivate(data))
  $effect(() => {
    ready = paste ? loaded : path.trim() !== ''
  })
</script>

<div class="picker">
  {#if !paste}
    {#if keys.length}
      <div class="keys" role="radiogroup" aria-label={t('keyPick.found')}>
        {#each keys as k (k.path)}
          <button class="key" role="radio" aria-checked={path === k.path} onclick={() => choose(k)}>
            <span class="dot" aria-hidden="true">{#if path === k.path}<Icon name="check" size={13} stroke={2.4} />{/if}</span>
            <span class="name mono">{k.name}</span>
            {#if k.encrypted}<span class="tag"><Icon name="vault" size={11} />{t('keyPick.passphrase')}</span>{/if}
            <span class="type">{k.type}</span>
          </button>
        {/each}
      </div>
    {/if}
    <div class="row">
      <input {id} class="input mono" value={path} oninput={(e) => typed(e.currentTarget.value)} placeholder="~/.ssh/id_ed25519"
        spellcheck="false" autocomplete="off" aria-invalid={!!error} />
      <button class="btn" onclick={browse}>{t('addServer.chooseFile')}</button>
    </div>
    {#if error}<span class="error">{error}</span>{/if}
    <button class="swap" onclick={() => setMode(true)}>{t('keyPick.paste')}</button>
  {:else}
    {#if loaded}
      <div class="loaded">
        <Icon name="key" size={15} />
        <span class="grow">{fileName || t('keyPick.pasted')}</span>
        <button class="btn sm" onclick={clearData}>{t('common.remove')}</button>
      </div>
    {:else}
      <textarea {id} class="textarea mono" rows="5" bind:value={data} placeholder={'-----BEGIN OPENSSH PRIVATE KEY-----\n…\n-----END OPENSSH PRIVATE KEY-----'}
        spellcheck="false" autocomplete="off" aria-invalid={!!(pasteIssue || error)}></textarea>
    {/if}
    {#if pasteIssue || error}<span class="error">{pasteIssue || error}</span>{/if}
    {#if isPortal}
      {#if !loaded}<button class="swap" onclick={browse}>{t('keyPick.upload')}</button>{/if}
    {:else}
      <button class="swap" onclick={() => setMode(false)}>{t('keyPick.useFile')}</button>
    {/if}
  {/if}
</div>

<style>
  .picker { display: flex; flex-direction: column; gap: 8px; }
  .keys { display: flex; flex-direction: column; border: 1px solid var(--line); border-radius: var(--r); overflow: hidden; }
  .key { display: flex; align-items: center; gap: 10px; padding: 9px 12px; background: none; border: 0; border-top: 1px solid var(--line); text-align: left; cursor: pointer; color: var(--ink-2); font: inherit; }
  .key:first-child { border-top: 0; }
  .key:hover { background: var(--hover); }
  .key[aria-checked='true'] { color: var(--ink); background: var(--sunken); }
  .dot { width: 16px; height: 16px; border-radius: 50%; border: 1.5px solid var(--line-strong); display: grid; place-items: center; flex: none; }
  .key[aria-checked='true'] .dot { background: var(--ink); border-color: var(--ink); color: var(--bg); }
  .name { font-size: 13px; flex: 1; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .type { font-size: var(--step--1); color: var(--muted); font-variant-numeric: tabular-nums; }
  .row .input { flex: 1; min-width: 0; }
  .loaded { display: flex; align-items: center; gap: 10px; padding: 8px 8px 8px 12px; border-radius: var(--r); background: var(--sunken); color: var(--ink); }
  .loaded > :global(svg) { color: var(--ink-2); }
  .grow { flex: 1; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .swap { align-self: flex-start; border: 0; background: none; padding: 0; color: var(--ink-2); font: inherit; font-size: var(--step--1); text-decoration: underline; text-underline-offset: 3px; cursor: pointer; }
  .swap:hover { color: var(--ink); }
  .error { font-size: 12.5px; color: var(--bad); }
</style>
