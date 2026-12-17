<script lang="ts">
  import { onDestroy, onMount } from 'svelte'
  import { Events } from '@wailsio/runtime'
  import { Deploys, toAppError, type AppError, type AppLogEvent } from '../../lib/api'
  import { t } from '../../lib/i18n.svelte'
  import LogViewer from '../../lib/components/LogViewer.svelte'
  import ErrorCard from '../../lib/components/ErrorCard.svelte'
  import Icon from '../../lib/components/Icon.svelte'

  let { targetId, ready }: { targetId: string; ready: boolean } = $props()

  let lines = $state<string[]>([])
  let streaming = $state(false)
  let starting = $state(false)
  let err = $state<AppError | null>(null)
  const offs: (() => void)[] = []

  onMount(() => {
    offs.push(
      Events.On('app:log', (ev) => {
        const d = ev.data as AppLogEvent
        if (d.targetId === targetId && d.lines) {
          lines.push(...d.lines)
          if (lines.length > 20000) lines.splice(0, lines.length - 20000)
        }
      }),
      Events.On('app:log-ended', (ev) => {
        const d = ev.data as Record<string, string>
        if (d.targetId !== targetId) return
        streaming = false
        if (d.errorCode) err = { code: d.errorCode, params: {}, detail: '' }
      }),
    )
    if (ready) start()
  })

  onDestroy(() => {
    offs.forEach((o) => o())
    if (streaming) Deploys.StopAppLogs(targetId)
  })

  async function start() {
    err = null
    starting = true
    try {
      lines = []
      await Deploys.StartAppLogs(targetId, 300)
      streaming = true
    } catch (e) {
      err = toAppError(e)
    } finally {
      starting = false
    }
  }

  async function stop() {
    await Deploys.StopAppLogs(targetId)
    streaming = false
  }
</script>

<div class="section">
  {#if !ready}
    <div class="note"><Icon name="info" size={16} /><span>{t('appLogs.notDeployed')}</span></div>
  {:else}
    <div class="row">
      <p class="muted small">{streaming ? t('appLogs.streaming') : t('appLogs.stopped')}</p>
      <span class="spacer"></span>
      {#if streaming}
        <button class="btn sm" onclick={stop}><Icon name="pause" size={14} />{t('appLogs.stop')}</button>
      {:else}
        <button class="btn sm" onclick={start} disabled={starting}>{#if starting}<span class="spin"></span>{:else}<Icon name="play" size={14} />{/if}{t('appLogs.start')}</button>
      {/if}
    </div>
    {#if err}<ErrorCard error={err} compact />{/if}
    <LogViewer {lines} height={480} />
  {/if}
</div>
