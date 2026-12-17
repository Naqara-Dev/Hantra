<script lang="ts">
  import { t } from '../i18n.svelte'
  import Icon from './Icon.svelte'
  import { toasts } from '../stores/toasts.svelte'

  let { lines, height = 360, follow = true }: { lines: string[]; height?: number; follow?: boolean } = $props()

  const ROW = 20
  let box: HTMLDivElement | undefined = $state()
  let scrollTop = $state(0)
  let stick = $state(true)
  let query = $state('')
  let hit = $state(0)

  $effect(() => {
    stick = follow
  })

  const matches = $derived.by(() => {
    if (!query.trim()) return [] as number[]
    const q = query.toLowerCase()
    const out: number[] = []
    lines.forEach((l, i) => l.toLowerCase().includes(q) && out.push(i))
    return out
  })

  const total = $derived(lines.length)
  const first = $derived(Math.max(0, Math.floor(scrollTop / ROW) - 20))
  const last = $derived(Math.min(total, Math.ceil((scrollTop + height) / ROW) + 20))
  const visible = $derived(lines.slice(first, last))

  $effect(() => {
    void total
    if (stick && box) queueMicrotask(() => box && (box.scrollTop = box.scrollHeight))
  })

  function onScroll() {
    if (!box) return
    scrollTop = box.scrollTop
    stick = box.scrollHeight - box.scrollTop - box.clientHeight < ROW * 2
  }

  function jump(dir: number) {
    if (!matches.length || !box) return
    hit = (hit + dir + matches.length) % matches.length
    stick = false
    box.scrollTop = matches[hit] * ROW - height / 2
  }

  async function copyAll() {
    await navigator.clipboard.writeText(lines.join('\n'))
    toasts.push(t('common.copied'))
  }

  // Minimal ANSI SGR colouring, plus Hantra's own and error lines.
  const ansi = /\x1b\[([0-9;]*)m/g
  const palette: Record<string, string> = { '31': 'c-red', '32': 'c-green', '33': 'c-yellow', '34': 'c-blue', '35': 'c-magenta', '36': 'c-cyan', '90': 'c-dim', '2': 'c-dim' }
  function segments(line: string): { text: string; cls: string }[] {
    const out: { text: string; cls: string }[] = []
    let cls = ''
    let last = 0
    for (const m of line.matchAll(ansi)) {
      if (m.index! > last) out.push({ text: line.slice(last, m.index), cls })
      const codes = m[1].split(';')
      cls = codes.includes('0') || m[1] === '' ? '' : (codes.map((c) => palette[c]).find(Boolean) ?? cls)
      last = m.index! + m[0].length
    }
    if (last < line.length) out.push({ text: line.slice(last), cls })
    return out
  }
  function lineClass(l: string): string {
    if (l.startsWith('hantra:')) return 'own'
    if (/\bERROR\b|error:|failed/i.test(l)) return 'err'
    if (/^\s*(DEBUG|INFO) \[/.test(l)) return 'dim'
    return ''
  }
</script>

<div class="viewer">
  <div class="bar">
    <label class="search">
      <Icon name="search" size={15} />
      <span class="visually-hidden">{t('log.search')}</span>
      <input
        placeholder={t('log.search')}
        bind:value={query}
        onkeydown={(e) => e.key === 'Enter' && jump(e.shiftKey ? -1 : 1)}
      />
      {#if query}<span class="count">{matches.length ? `${hit + 1}/${matches.length}` : '0'}</span>{/if}
    </label>
    <div class="spacer"></div>
    <button class="btn ghost sm" class:on={stick} onclick={() => { stick = !stick; if (stick && box) box.scrollTop = box.scrollHeight }} aria-pressed={stick}>
      {t('log.follow')}
    </button>
    <button class="btn ghost sm" onclick={copyAll} disabled={!lines.length}><Icon name="copy" size={14} />{t('common.copy')}</button>
  </div>
  <!-- svelte-ignore a11y_no_noninteractive_tabindex (scrollable log must be reachable by keyboard) -->
  <div class="scroll selectable" bind:this={box} onscroll={onScroll} style:height="{height}px" tabindex="0" role="log" aria-live="off">
    {#if !lines.length}
      <div class="empty">{t('log.empty')}</div>
    {/if}
    <div style:height="{total * ROW}px" style:position="relative">
      <div style:transform="translateY({first * ROW}px)">
        {#each visible as l, i (first + i)}
          <div class="line {lineClass(l)}" class:hit={matches[hit] === first + i && !!query}>
            <span class="n">{first + i + 1}</span>
            <span class="txt">{#each segments(l) as seg}<span class={seg.cls}>{seg.text}</span>{/each}</span>
          </div>
        {/each}
      </div>
    </div>
  </div>
</div>

<style>
  .viewer { border: 1px solid var(--line); border-radius: var(--r-lg); overflow: hidden; background: var(--sunken); }
  .bar { display: flex; align-items: center; gap: 6px; padding: 6px 8px; border-bottom: 1px solid var(--line); background: var(--surface); }
  .search { display: flex; align-items: center; gap: 6px; color: var(--muted); padding: 0 8px; height: 28px; border-radius: var(--r-sm); background: var(--sunken); width: 260px; }
  .search input { border: 0; background: transparent; outline: none; flex: 1; min-width: 0; font-size: var(--step--1); color: var(--ink); }
  .count { font-size: 12px; font-variant-numeric: tabular-nums; }
  .btn.on { background: var(--sunken); }
  .scroll { overflow: auto; font-family: var(--mono); font-size: 12.5px; position: relative; }
  .empty { position: absolute; inset: 0; display: grid; place-items: center; color: var(--muted); font-family: var(--font); font-size: var(--step--1); }
  .line { height: 20px; line-height: 20px; white-space: pre; display: flex; padding-right: 12px; }
  .line:hover { background: color-mix(in srgb, var(--line) 50%, transparent); }
  .n { flex: none; width: 52px; padding-right: 12px; text-align: right; color: var(--muted); opacity: 0.55; user-select: none; -webkit-user-select: none; }
  .txt { color: var(--ink-2); }
  .own .txt { color: var(--ink); font-weight: 500; }
  .err .txt { color: var(--bad); }
  .dim .txt { color: var(--muted); }
  .hit { background: var(--signal-soft) !important; }
  .c-red { color: var(--bad); } .c-green { color: var(--ok); } .c-yellow { color: var(--warn); }
  .c-blue, .c-cyan { color: var(--info); } .c-magenta { color: #9a5fb0; } .c-dim { color: var(--muted); }
</style>
