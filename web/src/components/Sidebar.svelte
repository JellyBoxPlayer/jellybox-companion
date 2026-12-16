<script>
  import { serverLabel } from '../lib/api.js'
  import { route } from '../lib/route.svelte.js'
  import { waitingAlbums } from '../lib/jobs.svelte.js'
  import { theme, toggleTheme } from '../lib/theme.svelte.js'
  import { Icon, IconButton, StatusDot } from '../lib/ui'

  let { info, onSignOut, open = false, onNavigate } = $props()

  const owner = $derived(info.user?.owner)
  const waiting = $derived(waitingAlbums())

  const main = [
    { path: '/import', label: 'Import', icon: 'import' },
    { path: '/history', label: 'History', icon: 'history' },
  ]
  const settings = [
    { path: '/settings/folder', label: 'Music folder', icon: 'folder' },
    { path: '/settings/layout', label: 'Folder layout', icon: 'layout' },
    { path: '/settings/convert', label: 'Conversion', icon: 'convert' },
    { path: '/settings/server', label: 'Media server', icon: 'server' },
    { path: '/settings/lidarr', label: 'Lidarr', icon: 'lidarr' },
    { path: '/settings/devices', label: 'Devices', icon: 'devices' },
  ]
</script>

<nav class="sidebar" class:open aria-label="Main">
  <div class="brand">
    <img src="/logo.svg" alt="" width="24" height="24" />
    <span>JellyBox <span class="product">Companion</span></span>
  </div>

  <div class="group">
    {#each main as item}
      <a href="#{item.path}" class:active={route.path === item.path} onclick={onNavigate}>
        <Icon name={item.icon} />
        <span class="label">{item.label}</span>
        {#if item.path === '/import' && waiting}<span class="count">{waiting}</span>{/if}
      </a>
    {/each}
  </div>

  {#if owner}
    <div class="group">
      <div class="heading">Settings</div>
      {#each settings as item}
        <a href="#{item.path}" class:active={route.path === item.path} onclick={onNavigate}>
          <Icon name={item.icon} />
          <span class="label">{item.label}</span>
        </a>
      {/each}
    </div>
  {/if}

  <div class="foot">
    <div class="server">
      {#if info.server.reachable}
        <StatusDot kind="ok" /><span>{info.server.name} · {serverLabel(info.server.type)}</span>
      {:else if info.server.configured}
        <StatusDot kind="error" /><span>Media server not reachable</span>
      {:else}
        <StatusDot kind="off" /><span>No media server</span>
      {/if}
    </div>
    <div class="user">
      <div class="who">
        <span class="name">{info.user?.name}</span>
        <span class="version">{info.version === 'dev' ? 'dev build' : `v${info.version.replace(/^v/, '')}`}</span>
      </div>
      <IconButton icon={theme.id === 'leica' ? 'moon' : 'sun'} label={theme.id === 'leica' ? 'Dark theme' : 'Light theme'} size={16} tipSide="top" onclick={toggleTheme} />
      <IconButton icon="logout" label="Sign out" size={16} tipSide="top" onclick={onSignOut} />
    </div>
  </div>
</nav>

<style>
  .sidebar {
    position: fixed;
    inset: 0 auto 0 0;
    width: var(--sidebar-w);
    display: flex;
    flex-direction: column;
    gap: 1.25rem;
    padding: 1rem 0;
    background: var(--sidebar);
    border-right: 1px solid var(--line);
    z-index: 20;
  }
  .brand { display: flex; align-items: center; gap: 0.6rem; padding: 0.25rem 1.25rem 0.5rem; font-weight: 600; font-size: 15px; }
  .brand img { border-radius: 6px; }
  .product { color: var(--muted); font-weight: 500; }
  .group { display: flex; flex-direction: column; gap: 2px; }
  .heading { font-size: 11px; font-weight: 600; letter-spacing: 0.06em; text-transform: uppercase; color: var(--dim); padding: 0 1.25rem 0.35rem; }
  a {
    display: flex;
    align-items: center;
    gap: 0.65rem;
    height: 34px;
    padding: 0 1.25rem;
    color: var(--soft);
    text-decoration: none;
    font-size: 14px;
  }
  a:hover { background: rgba(var(--ink), 0.05); color: var(--text); }
  a.active { background: var(--primary-soft); color: var(--text); }
  a.active :global(svg) { color: var(--primary); }
  .label { flex: 1; }
  .count { min-width: 20px; padding: 0 6px; border-radius: 10px; background: var(--primary); color: var(--on-primary); font-size: 11px; font-weight: 600; text-align: center; line-height: 18px; }
  .foot { margin-top: auto; display: flex; flex-direction: column; gap: 0.6rem; padding: 0.75rem 1.25rem 0; border-top: 1px solid var(--line); font-size: 13px; }
  .server { display: flex; align-items: center; gap: 0.5rem; color: var(--muted); min-width: 0; }
  .server span:last-child { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .user { display: flex; align-items: center; gap: 0.5rem; }
  .who { flex: 1; min-width: 0; display: flex; flex-direction: column; }
  .name { color: var(--soft); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .version { color: var(--muted); font-size: 11px; }
  @media (max-width: 860px) {
    .sidebar { transform: translateX(-100%); transition: transform 0.2s ease; box-shadow: 0 0 40px rgba(0, 0, 0, 0.5); }
    .sidebar.open { transform: none; }
  }
</style>
