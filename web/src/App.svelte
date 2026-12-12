<script>
  import { api } from './lib/api.js'
  import { route, go } from './lib/route.svelte.js'
  import { connect } from './lib/jobs.svelte.js'
  import { Card, Icon, Notice } from './lib/ui'
  import Sidebar from './components/Sidebar.svelte'
  import SignupStep from './components/SignupStep.svelte'
  import LoginStep from './components/LoginStep.svelte'
  import SetupPage from './pages/SetupPage.svelte'
  import ImportPage from './pages/ImportPage.svelte'
  import HistoryPage from './pages/HistoryPage.svelte'
  import FolderPage from './pages/FolderPage.svelte'
  import LayoutPage from './pages/LayoutPage.svelte'
  import ServerPage from './pages/ServerPage.svelte'
  import ConvertPage from './pages/ConvertPage.svelte'

  let info = $state(null)
  let loadError = $state('')
  let menuOpen = $state(false)

  async function refresh() {
    try {
      info = await api('GET', '/info')
      loadError = ''
    } catch (e) {
      loadError = e.message
    }
  }

  async function signOut() {
    await api('DELETE', '/session')
    go('/import')
    await refresh()
  }

  const shell = $derived(info && info.user && !['signup', 'login', 'library'].includes(info.step))
  const owner = $derived(info?.user?.owner)
  const page = $derived(route.path.startsWith('/settings') && !owner ? '/import' : route.path)

  $effect(() => {
    if (info?.can_import) return connect()
  })

  refresh()
</script>

{#if loadError}
  <main class="center"><Notice kind="error">The companion didn't answer: {loadError}</Notice></main>
{:else if !info}
  <main class="center"><p class="muted">Loading…</p></main>
{:else if info.step === 'signup'}
  <main class="center"><SignupStep onDone={refresh} /></main>
{:else if info.step === 'login'}
  <main class="center"><LoginStep {info} onDone={refresh} /></main>
{:else if info.step === 'library'}
  <SetupPage {info} onDone={refresh} />
{:else if shell}
  <Sidebar {info} onSignOut={signOut} open={menuOpen} onNavigate={() => (menuOpen = false)} />
  {#if menuOpen}<button class="scrim" aria-label="Close menu" onclick={() => (menuOpen = false)}></button>{/if}
  <div class="topbar">
    <button class="menu" aria-label="Open menu" onclick={() => (menuOpen = true)}><Icon name="menu" size={22} /></button>
    <img src="/logo.svg" alt="" width="22" height="22" />
    <span>JellyBox <span class="muted">Companion</span></span>
  </div>
  <main class="content">
    {#if info.step === 'waiting'}
      <Card>
        <h2>Almost there</h2>
        <p class="muted" style="margin:0">The companion's admin needs to finish setting it up before music can be imported.</p>
      </Card>
    {:else if !info.can_import}
      <Card>
        <h2>Importing is for admins</h2>
        <p class="muted" style="margin:0">Only admins can add music right now.</p>
      </Card>
    {:else if page === '/history'}
      <HistoryPage />
    {:else if page === '/settings/folder'}
      <FolderPage {info} onChange={refresh} />
    {:else if page === '/settings/layout'}
      <LayoutPage />
    {:else if page === '/settings/convert'}
      <ConvertPage />
    {:else if page === '/settings/server'}
      <ServerPage {info} onChange={refresh} />
    {:else}
      <ImportPage {info} />
    {/if}
  </main>
{/if}

<style>
  .center { min-height: 100vh; display: grid; place-items: center; padding: 1rem; }
  .content { margin-left: var(--sidebar-w); padding: 1.75rem 2rem 4rem; max-width: calc(1080px + var(--sidebar-w)); }
  .topbar { display: none; }
  .scrim { display: none; }
  @media (max-width: 860px) {
    .content { margin-left: 0; padding: 1.25rem 1rem 3rem; }
    .topbar {
      position: sticky;
      top: 0;
      z-index: 10;
      display: flex;
      align-items: center;
      gap: 0.6rem;
      height: 52px;
      padding: 0 0.75rem;
      background: var(--sidebar);
      border-bottom: 1px solid var(--line);
      font-weight: 600;
    }
    .topbar img { border-radius: 5px; }
    .menu { display: grid; place-items: center; width: 36px; height: 36px; border: 0; border-radius: var(--r-sm); background: none; color: var(--text); cursor: pointer; }
    .scrim { display: block; position: fixed; inset: 0; z-index: 15; border: 0; background: rgba(0, 0, 0, 0.5); }
  }
</style>
