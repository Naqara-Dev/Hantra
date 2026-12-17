<script lang="ts">
  import { onMount } from 'svelte'
  import { Servers, type ServerView } from '../lib/api'
  import { router } from '../lib/stores/router.svelte'
  import { t, fmtMB, fmtRelative } from '../lib/i18n.svelte'
  import Icon from '../lib/components/Icon.svelte'
  import Avatar from '../lib/components/Avatar.svelte'
  import EmptyState from '../lib/components/EmptyState.svelte'

  let list = $state<ServerView[] | null>(null)
  onMount(async () => (list = (await Servers.List()) ?? []))
</script>

<div class="page">
  <header class="page-head">
    <div class="titles">
      <h1>{t('servers.title')}</h1>
      <p>{t('servers.subtitle')}</p>
    </div>
    {#if list?.length}<button class="btn primary" onclick={() => router.go({ name: 'server-new' })}><Icon name="plus" size={16} />{t('servers.add')}</button>{/if}
  </header>

  {#if list && !list.length}
    <EmptyState icon="server" title={t('servers.emptyTitle')} text={t('servers.emptyText')}>
      <button class="btn primary" onclick={() => router.go({ name: 'server-new' })}><Icon name="plus" size={16} />{t('servers.add')}</button>
    </EmptyState>
  {:else if list}
    <div class="list">
      {#each list as s (s.id)}
        {@const low = s.diskTotalMb > 0 && s.diskFreeMb < 2048}
        <div class="srv" role="button" tabindex="0" onclick={() => router.go({ name: 'server', id: s.id })} onkeydown={(e) => e.key === 'Enter' && router.go({ name: 'server', id: s.id })}>
          <div class="ident">
            <Avatar name={s.name} size={32} />
            <div class="who">
              <strong>{s.name}</strong>
              <span class="mono small muted truncate">{s.user}@{s.host}{s.port !== 22 ? `:${s.port}` : ''}</span>
            </div>
          </div>
          <div class="sys"><span class="small">{s.os || t('common.unknown')}</span>{#if s.arch}<span class="small muted mono">{s.arch}</span>{/if}</div>
          <div class="small" class:warn={low}>{s.diskTotalMb ? t('server.freeShort', { free: fmtMB(s.diskFreeMb) }) : ''}</div>
          <div class="small muted">{t('servers.apps', { n: s.appCount })}</div>
          <div class="state" class:ok={s.keyInstalled}>
            {#if s.keyInstalled}
              <Icon name="circle-check" size={14} /><span class="small">{t('servers.ready')}</span>
            {:else}
              <Icon name="key" size={14} /><span class="small">{t('servers.needsKey')}</span>
            {/if}
          </div>
          <span class="small muted when">{s.lastCheckedAt ? t('servers.checked', { when: fmtRelative(s.lastCheckedAt) }) : ''}</span>
        </div>
      {/each}
    </div>
  {/if}
</div>

<style>
  .sys { display: flex; flex-direction: column; gap: 2px; min-width: 0; }
  .srv { display: grid; grid-template-columns: minmax(210px, 1.4fr) minmax(120px, 1fr) 104px 56px 92px minmax(0, auto); gap: 18px; align-items: center; padding: 15px 18px; cursor: pointer; }
  .srv:hover { background: var(--hover); }
  .ident { display: flex; align-items: center; gap: 12px; min-width: 0; }
  .who { display: flex; flex-direction: column; gap: 2px; min-width: 0; }
  .who strong { font-size: var(--step-1); }
  .state { display: flex; align-items: center; gap: 7px; }
  .state { color: var(--warn); }
  .state.ok { color: var(--ok); }
  .state .small { color: var(--ink-2); }
  .warn { color: var(--warn); }
  .when { text-align: right; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  @media (max-width: 760px) {
    .srv { grid-template-columns: minmax(0, 1fr) auto; gap: 8px 12px; padding: 14px 8px; }
    .srv > :nth-child(n + 2):not(.state) { display: none; }
  }
</style>
