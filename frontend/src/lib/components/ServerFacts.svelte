<script lang="ts">
  import type { Server } from '../api'
  import { t, fmtMB } from '../i18n.svelte'
  import Icon from './Icon.svelte'

  let { server }: { server: Server } = $props()
  const used = $derived(server.diskTotalMb ? 1 - server.diskFreeMb / server.diskTotalMb : 0)
  const low = $derived(server.diskTotalMb > 0 && server.diskFreeMb < 2048)
</script>

<div class="facts">
  <div class="fact">
    <Icon name="box" size={17} />
    <div><span class="k">{t('server.os')}</span><span class="v">{server.os || t('common.unknown')}</span></div>
  </div>
  <div class="fact">
    <Icon name="cpu" size={17} />
    <div><span class="k">{t('server.arch')}</span><span class="v mono">{server.arch || t('common.unknown')}</span></div>
  </div>
  <div class="fact">
    <Icon name="memory" size={17} />
    <div><span class="k">{t('server.ram')}</span><span class="v">{server.ramMb ? fmtMB(server.ramMb) : t('common.unknown')}</span></div>
  </div>
  <div class="fact" class:warn={low}>
    <Icon name="disk" size={17} />
    <div>
      <span class="k">{t('server.disk')}</span>
      <span class="v">{server.diskTotalMb ? t('server.diskFree', { free: fmtMB(server.diskFreeMb), total: fmtMB(server.diskTotalMb) }) : t('common.unknown')}</span>
      {#if server.diskTotalMb}<span class="meter"><span style:width="{Math.round(used * 100)}%"></span></span>{/if}
    </div>
  </div>
  <div class="fact">
    <Icon name="box" size={17} />
    <div><span class="k">Docker</span><span class="v">{server.dockerInstalled ? server.dockerVersion : t('server.dockerAuto')}</span></div>
  </div>
</div>
{#if low}
  <div class="note warn"><Icon name="alert" size={16} /><span>{t('server.diskLow')}</span></div>
{/if}

<style>
  .facts { display: grid; grid-template-columns: repeat(auto-fit, minmax(170px, 1fr)); gap: 1px; background: var(--line); border: 1px solid var(--line); border-radius: var(--r-lg); overflow: hidden; }
  .fact { display: flex; gap: 12px; padding: 14px 16px; background: var(--surface); color: var(--muted); }
  .fact > div { display: flex; flex-direction: column; gap: 2px; min-width: 0; flex: 1; }
  .k { font-size: 12.5px; }
  .v { color: var(--ink); font-weight: 500; }
  .warn .v { color: var(--warn); }
  .meter { height: 4px; border-radius: 4px; background: var(--sunken); overflow: hidden; margin-top: 6px; }
  .meter span { display: block; height: 100%; background: var(--ink-2); }
  .warn .meter span { background: var(--warn); }
  .note { margin-top: 12px; }
</style>
