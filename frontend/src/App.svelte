<script lang="ts">
  import { onMount } from 'svelte'
  import { app } from './lib/stores/app.svelte'
  import { router } from './lib/stores/router.svelte'
  import { runs } from './lib/stores/runs.svelte'
  import Sidebar from './lib/components/Sidebar.svelte'
  import Toasts from './lib/components/Toasts.svelte'
  import McpApproval from './lib/components/McpApproval.svelte'
  import UpdateDialog from './lib/components/UpdateDialog.svelte'
  import { updates } from './lib/stores/update.svelte'
  import Splash from './lib/components/Splash.svelte'
  import Onboarding from './pages/Onboarding.svelte'
  import Unlock from './pages/Unlock.svelte'
  import Projects from './pages/Projects.svelte'
  import ProjectDetail from './pages/ProjectDetail.svelte'
  import AddProject from './pages/AddProject.svelte'
  import Servers from './pages/Servers.svelte'
  import ServerDetail from './pages/ServerDetail.svelte'
  import AddServer from './pages/AddServer.svelte'
  import VaultPage from './pages/Vault.svelte'
  import History from './pages/History.svelte'
  import Settings from './pages/Settings.svelte'
  import PortalLogin from './pages/PortalLogin.svelte'
  import { isPortal, portalState, checkSession } from './lib/portal.svelte'

  // The splash stays long enough for its animation to read, never longer
  // than loading takes.
  let minShown = $state(false)
  let started = false
  async function start() {
    if (isPortal) {
      await checkSession()
      if (!portalState.signedIn) return
    }
    started = true
    runs.start()
    app.init()
    updates.init()
  }
  // Signed in from the login screen. After a session ran out mid use, a
  // reload brings every screen back with fresh data.
  function signedIn() {
    if (started) location.reload()
    else start()
  }
  onMount(() => {
    start()
    // Mock screenshots (?shot) skip the splash.
    const skip = import.meta.env.MODE === 'mock' && new URLSearchParams(location.search).has('shot')
    const t = setTimeout(() => (minShown = true), skip ? 0 : 1100)
    return () => clearTimeout(t)
  })
  const needLogin = $derived(isPortal && portalState.checked && !portalState.signedIn)
  const booting = $derived(isPortal && !portalState.checked ? true : !needLogin && (!app.ready || !minShown))

  const route = $derived(router.route)
  const showOnboarding = $derived(app.ready && (!app.settings?.onboarded || !app.status?.vault.initialized))
</script>

{#if booting}
  <Splash />
{/if}
{#if needLogin}
  <PortalLogin onsignedin={signedIn} />
{:else if !app.ready}
  <div class="boot"></div>
{:else if showOnboarding}
  <Onboarding />
{:else}
  <div class="shell" class:portal={isPortal}>
    <Sidebar />
    <main id="main">
      <div class="drag" aria-hidden="true"></div>
      {#key route.name + ('id' in route ? route.id : '')}
        {#if route.name === 'projects'}<Projects />
        {:else if route.name === 'project'}<ProjectDetail id={route.id} tab={route.tab} />
        {:else if route.name === 'project-new'}<AddProject />
        {:else if route.name === 'servers'}<Servers />
        {:else if route.name === 'server'}<ServerDetail id={route.id} section={route.section} />
        {:else if route.name === 'server-new'}<AddServer />
        {:else if route.name === 'vault'}<VaultPage />
        {:else if route.name === 'history'}<History />
        {:else if route.name === 'settings'}<Settings />
        {/if}
      {/key}
    </main>
  </div>
  {#if app.vaultLocked}<Unlock />{/if}
{/if}
<Toasts />
<McpApproval />
<UpdateDialog />

<style>
  .boot { height: 100%; background: var(--bg); }
  .shell { display: grid; grid-template-columns: 224px 1fr; height: 100%; }
  main { position: relative; overflow: auto; background: var(--bg); border-left: 1px solid var(--line); }
  /* Phones: the sidebar becomes a bar on top. */
  @media (max-width: 760px) {
    .shell { grid-template-columns: 1fr; grid-template-rows: auto 1fr; }
    main { border-left: 0; border-top: 1px solid var(--line); }
  }
  .drag { position: sticky; top: 0; height: 28px; margin-bottom: -28px; z-index: 5; --wails-draggable: drag; }
</style>
