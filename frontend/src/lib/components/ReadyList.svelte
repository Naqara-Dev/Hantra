<script lang="ts">
  import type { ReadyCheck, Readiness } from '../api'
  import { t, tk, fmtRelative } from '../i18n.svelte'
  import Icon from './Icon.svelte'
  import CopyField from './CopyField.svelte'

  let { result, checking = false, onfix, fixing = '', onlyIssues = false }: {
    result: Readiness | null
    onlyIssues?: boolean
    checking?: boolean
    onfix?: (action: string, check: ReadyCheck) => void
    fixing?: string
  } = $props()

  const WEB_SERVERS = ['nginx', 'caddy', 'apache2', 'httpd', 'lighttpd']

  // Shell commands shown for problems only fixable on the server. They are
  // not translated: the user pastes them into a terminal.
  function command(c: ReadyCheck): string {
    const user = c.params?.user || 'deploy'
    if (c.key === 'ports' && c.code === 'PORT_IN_USE') {
      // Only a web server that serves nothing may be stopped, and only that
      // one. Anything else gets a command that just shows who holds the port.
      const owner = c.params?.owner ?? ''
      if (c.note === 'webIdle' && WEB_SERVERS.includes(owner)) return `sudo systemctl disable --now ${owner}`
      if (!c.note) return `sudo ss -ltnp | grep -E ':(80|443) '`
      return ''
    }
    if (c.key !== 'serverDocker') return ''
    switch (c.note) {
      case 'needsCurl': return 'apt-get update && apt-get install -y curl'
      case 'notRoot': return `curl -fsSL https://get.docker.com | sudo sh && sudo usermod -aG docker ${user}`
      case 'noGroup': return `sudo usermod -aG docker ${user}`
    }
    return ''
  }

  function fmtMB(mb: string) {
    const n = Number(mb)
    return n >= 1024 ? `${(n / 1024).toFixed(n >= 10240 ? 0 : 1)} GB` : `${n} MB`
  }

  function detail(c: ReadyCheck): string {
    const p = { ...(c.params ?? {}) } as Record<string, string>
    if (p.free) p.free = fmtMB(p.free)
    if (c.note) return tk(`readyNote.${c.key}.${c.note}`, p, '')
    if (c.state === 'ok') return tk(`ready.ok.${c.key}`, p, '')
    if (c.code) {
      const title = tk(`error.${c.code}.title`, p, c.code)
      const hint = tk(`error.${c.code}.hint`, p, '')
      return hint ? `${title} ${hint}` : title
    }
    return ''
  }

  const ICON: Record<string, string> = { ok: 'circle-check', warn: 'alert', fail: 'circle-x', skip: 'circle-dashed' }
  // When nothing needs attention the list folds into one line.
  let expanded = $state(false)
  const allGood = $derived(!!result && !checking && (result.checks ?? []).every((c) => !c || c.state === 'ok' || c.state === 'skip'))
  const okCount = $derived((result?.checks ?? []).filter((c) => c?.state === 'ok').length)
  const shown = $derived((result?.checks ?? []).filter((c): c is ReadyCheck => !!c && c.state !== 'skip' && (!onlyIssues || c.state !== 'ok')))
  const skipped = $derived((result?.checks ?? []).filter((c) => c?.state === 'skip').length)
</script>

{#if allGood && !expanded && !onlyIssues}
  <button class="summary" onclick={() => (expanded = true)} aria-expanded="false">
    <Icon name="circle-check" size={16} />
    <span class="label">{t('ready.allGood')}</span>
    <span class="small faint">{t('ready.allGoodCount', { n: okCount })}</span>
    <span class="spacer"></span>
    <span class="small faint">{fmtRelative(result!.checkedAt)}</span>
    <Icon name="chevron" size={14} />
  </button>
{:else}
<ul class="ready" aria-busy={checking}>
  {#if !result}
    {#each [0, 1, 2, 3, 4] as i (i)}
      <li class="row"><span class="sk" style="width: 16px; height: 16px; border-radius: 50%"></span><span class="sk" style="width: {34 - i * 3}%; height: 10px"></span></li>
    {/each}
  {:else}
    {#each shown as c (c.key)}
      {@const cmd = c.state !== 'ok' ? command(c) : ''}
      <li class="row {c.state}" class:dim={checking}>
        <span class="glyph"><Icon name={ICON[c.state]} size={16} /></span>
        <div class="body">
          <span class="label">{tk(`ready.key.${c.key}`)}</span>
          {#if detail(c)}<span class="detail">{detail(c)}</span>{/if}
          {#if cmd}<div class="cmd"><CopyField value={cmd} wrap /></div>{/if}
        </div>
        {#if c.fix && c.state !== 'ok' && onfix}
          {#if c.fix === 'installDocker'}
            <a class="btn sm" href="https://docs.docker.com/get-started/get-docker/" target="_blank" rel="noreferrer">{t('ready.fix.installDocker')}</a>
          {:else}
            <button class="btn sm" class:primary={c.state === 'fail'} disabled={!!fixing || checking} onclick={() => onfix(c.fix, c)}>
              {#if fixing === c.fix}<span class="spin"></span>{/if}{tk(`ready.fix.${c.fix}`)}
            </button>
          {/if}
        {/if}
      </li>
    {/each}
  {/if}
</ul>
{#if result}
  {#if allGood && !onlyIssues}<button class="btn ghost sm fold" onclick={() => (expanded = false)}>{t('ready.fold')}</button>{/if}
  <p class="foot small faint">
    {checking ? t('ready.checking') : t('ready.checkedAt', { when: fmtRelative(result.checkedAt) })}
    {#if onlyIssues && okCount}<span>{t('ready.allGoodCount', { n: okCount })}</span>{/if}
    {#if skipped && !checking && !allGood}<span>{t('ready.skipped')}</span>{/if}
  </p>
{/if}
{/if}

<style>
  .ready { list-style: none; margin: 0; padding: 0; border-top: 1px solid var(--line); }
  .row { display: grid; grid-template-columns: 18px minmax(0, 1fr) auto; gap: 12px; align-items: start; padding: 11px 2px; border-bottom: 1px solid var(--line); transition: opacity 150ms; }
  .row.dim { opacity: 0.55; }
  .glyph { display: grid; place-items: center; height: 20px; color: var(--faint); }
  .ok .glyph { color: var(--ok); }
  .warn .glyph { color: var(--warn); }
  .fail .glyph { color: var(--bad); }
  .body { display: flex; flex-direction: column; gap: 2px; min-width: 0; }
  .label { font-weight: 500; line-height: 20px; }
  .detail { color: var(--muted); font-size: var(--step--1); max-width: 70ch; }
  .fail .detail { color: var(--ink-2); }
  .cmd { margin-top: 6px; }
  .row > :global(.btn) { margin-top: -2px; }
  .summary { display: flex; align-items: center; gap: 10px; width: 100%; padding: 12px 2px; border: 0; border-top: 1px solid var(--line); border-bottom: 1px solid var(--line); background: none; color: var(--ink); cursor: pointer; text-align: left; }
  .summary > :global(svg:first-child) { color: var(--ok); }
  .summary > :global(svg:last-child) { color: var(--faint); }
  .summary:hover { background: var(--hover); }
  .fold { float: right; margin-top: 4px; }
  .foot { display: flex; gap: 10px; margin-top: 8px; }
</style>
