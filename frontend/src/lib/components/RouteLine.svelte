<script lang="ts">
  import type { Stage } from '../api'
  import { tk, fmtDuration } from '../i18n.svelte'
  import Icon from './Icon.svelte'

  let { stages, compact = false }: { stages: Stage[]; compact?: boolean } = $props()

  let now = $state(Date.now())
  $effect(() => {
    if (!stages.some((s) => s.status === 'running')) return
    const id = setInterval(() => (now = Date.now()), 500)
    return () => clearInterval(id)
  })

  function duration(s: Stage): string {
    if (!s.startedAt) return ''
    const end = s.finishedAt || (s.status === 'running' ? now : 0)
    return end ? fmtDuration(end - s.startedAt) : ''
  }
</script>

<!--
  The delivery route: each stage is a stop on one line. Finished legs are
  painted in signal yellow; the running stop carries a parcel along the
  next leg.
-->
<ol class="route" class:compact aria-label={tk('deploy.progress')}>
  {#each stages as s, i (s.key)}
    <li class="stop {s.status}" aria-current={s.status === 'running' ? 'step' : undefined}>
      <div class="track">
        {#if i > 0}<span class="leg in" class:filled={s.status !== 'pending'}></span>{/if}
        <span class="dot">
          {#if s.status === 'done'}<Icon name="check" size={11} stroke={2.6} />
          {:else if s.status === 'failed'}<Icon name="x" size={11} stroke={2.6} />{/if}
        </span>
        {#if i < stages.length - 1}
          <span class="leg out" class:filled={s.status === 'done'}>
            {#if s.status === 'running'}<span class="parcel"></span>{/if}
          </span>
        {/if}
      </div>
      {#if !compact}
        <div class="label">{tk('stage.' + s.key)}</div>
        <div class="time">{duration(s)}</div>
      {/if}
    </li>
  {/each}
</ol>

<style>
  .route { list-style: none; margin: 0; padding: 0; display: grid; grid-auto-flow: column; grid-auto-columns: 1fr; }
  .stop { display: flex; flex-direction: column; align-items: center; min-width: 0; }
  .track { position: relative; width: 100%; height: 22px; display: flex; align-items: center; justify-content: center; }
  .leg { position: absolute; top: 50%; height: 3px; margin-top: -1.5px; background: repeating-linear-gradient(90deg, var(--line-strong) 0 6px, transparent 6px 10px); }
  .leg.in { left: 0; right: 50%; }
  .leg.out { left: 50%; right: 0; overflow: hidden; }
  .leg.filled { background: var(--signal-line); }
  .dot {
    position: relative; z-index: 1; width: 18px; height: 18px; border-radius: 50%;
    background: var(--surface); border: 2px solid var(--line-strong);
    display: grid; place-items: center; color: var(--signal-ink);
    transition: background 200ms, border-color 200ms;
  }
  .done .dot { background: var(--signal); border-color: var(--signal-line); }
  .running .dot { border-color: var(--signal-line); border-width: 5px; background: var(--surface); }
  .failed .dot { background: var(--bad); border-color: var(--bad); color: #fff; }
  .parcel {
    position: absolute; top: -2.5px; left: 0; width: 18px; height: 8px; border-radius: 2px;
    background: var(--signal); box-shadow: 0 0 0 1.5px var(--signal-line);
    animation: carry 1.8s cubic-bezier(0.45, 0, 0.3, 1) infinite;
  }
  @keyframes carry {
    0% { left: -20px; }
    100% { left: 100%; }
  }
  .label { margin-top: 10px; font-weight: 500; font-size: var(--step--1); text-align: center; color: var(--muted); padding: 0 4px; }
  .done .label, .running .label { color: var(--ink); }
  .failed .label { color: var(--bad); }
  .time { font-size: 12px; color: var(--muted); font-variant-numeric: tabular-nums; min-height: 18px; }
  .compact .track { height: 14px; }
  .compact .dot { width: 10px; height: 10px; border-width: 1.5px; }
  .compact .dot :global(svg) { display: none; }
  .compact .running .dot { border-width: 3px; }
  .compact .leg { height: 2px; margin-top: -1px; }
  .compact .parcel { display: none; }
</style>
