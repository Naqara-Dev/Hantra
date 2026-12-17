<script lang="ts">
  // Asks the user before an AI assistant deploys, rolls back or restarts.
  import { onMount } from 'svelte'
  import { Events } from '@wailsio/runtime'
  import { System, type MCPApproval, type MCPStarted } from '../api'
  import { t, tk } from '../i18n.svelte'
  import { runs } from '../stores/runs.svelte'
  import { toasts } from '../stores/toasts.svelte'
  import Dialog from './Dialog.svelte'
  import Icon from './Icon.svelte'

  let queue = $state<MCPApproval[]>([])
  const current = $derived(queue[0])

  onMount(() => {
    const offAsk = Events.On('mcp:approval', (ev) => {
      queue.push(ev.data as MCPApproval)
    })
    const offGone = Events.On('mcp:approval-gone', (ev) => {
      queue = queue.filter((q) => q.id !== (ev.data as string))
    })
    const offStarted = Events.On('mcp:started', (ev) => {
      const d = ev.data as MCPStarted
      runs.track(d.runId)
      toasts.push(t('mcp.started', { action: tk(`mcp.action.${d.action}`), project: d.project }), 'info')
    })
    return () => {
      offAsk()
      offGone()
      offStarted()
    }
  })

  function answer(allow: boolean) {
    const q = queue.shift()
    if (q) System.AnswerMCP(q.id, allow)
  }
</script>

<Dialog open={!!current} title={t('mcp.askTitle')} width={460} onclose={() => answer(false)}>
  {#if current}
    <div class="ask">
      <span class="who"><Icon name="plug" size={18} /></span>
      <p>{t('mcp.askText', { client: current.client, action: tk(`mcp.action.${current.action}`), project: current.project })}</p>
    </div>
    {#if current.detail}<p class="small muted">{t('mcp.askVersion', { version: current.detail })}</p>{/if}
  {/if}
  {#snippet actions()}
    <button class="btn" onclick={() => answer(false)}>{t('mcp.deny')}</button>
    <button class="btn primary" onclick={() => answer(true)}>{t('mcp.allow')}</button>
  {/snippet}
</Dialog>

<style>
  .ask { display: flex; gap: 12px; align-items: flex-start; }
  .who { display: grid; place-items: center; width: 34px; height: 34px; border-radius: 9px; background: var(--raised); color: var(--ink-2); flex: none; }
  .ask p { margin-top: 6px; }
</style>
