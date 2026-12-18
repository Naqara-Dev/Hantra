<script lang="ts">
  import { Servers } from '../api'
  import { t } from '../i18n.svelte'
  import CopyField from './CopyField.svelte'
  import Segmented from './Segmented.svelte'

  // The block a user adds to the server's own web server so the domain
  // reaches kamal-proxy. Hantra shows it and never applies it.
  let { targetId, domain }: { targetId: string; domain: string } = $props()

  let owner = $state('nginx')
  let config = $state('')
  let apply = $state('')
  let cloudflare = $state(false)

  $effect(() => {
    const o = owner
    void domain
    Servers.WebServerBlock(targetId, o).then(
      (b) => {
        config = b?.config ?? ''
        apply = b?.apply ?? ''
        cloudflare = !!b?.cloudflare
      },
      () => (config = ''),
    )
  })
</script>

{#if config}
  <div class="block">
    <div class="head">
      <strong>{t('webBlock.title', { domain })}</strong>
      <Segmented label={t('server.kind.web')} bind:value={owner} options={[{ id: 'nginx', label: 'nginx' }, { id: 'caddy', label: 'Caddy' }, { id: 'apache2', label: 'Apache' }]} />
    </div>
    <p class="small muted">{t('webBlock.text')}</p>
    {#if cloudflare}<p class="small muted">{t('webBlock.cloudflare', { domain })}</p>{/if}
    <CopyField value={config} wrap />
    {#if apply}
      <p class="small muted">{t('webBlock.apply')}</p>
      <CopyField value={apply} />
    {/if}
  </div>
{/if}

<style>
  .block { display: flex; flex-direction: column; gap: 8px; margin-top: 4px; }
  .head { display: flex; align-items: center; gap: 12px; flex-wrap: wrap; justify-content: space-between; }
</style>
