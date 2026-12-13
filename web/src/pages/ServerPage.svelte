<script>
  import { api, serverLabel } from '../lib/api.js'
  import { Task } from '../lib/task.svelte.js'
  import { Badge, Button, FormRow, Notice, PageHeader, Panel, Select, StatusDot, TextField } from '../lib/ui'

  let { info, onChange } = $props()
  let url = $state('')
  let key = $state('')
  let editing = $state(false)
  const task = new Task()
  const folderTask = new Task()

  const server = $derived(info.server)
  const formOpen = $derived(editing || !server.configured || !server.has_key)
  const folderOptions = $derived([
    ['', 'Scan the whole library'],
    ...(server.folders || []).map((f) => [f.id, f.path ? `${f.name} · ${f.path}` : f.name]),
  ])
  const missing = $derived(!url.trim() ? 'Type the server address first.' : !key.trim() ? 'Paste an API key first.' : '')

  $effect(() => {
    if (!url && server.url) url = server.url
  })

  function connect(e) {
    e.preventDefault()
    task.run(async () => {
      await api('POST', '/setup/server', { url, key })
      editing = false
      key = ''
      await onChange()
    })
  }

  const disconnect = () => task.run(async () => {
    await api('DELETE', '/setup/server')
    url = ''
    await onChange()
  })

  const setFolder = (library, folder) => folderTask.run(async () => {
    await api('PUT', '/setup/server/folder', { library, folder })
    await onChange()
  })
</script>

<PageHeader title="Media server" description="Optional. With an API key, the server scans each new album right away." />

<Panel flush>
  <FormRow label="Status">
    <div class="row">
      {#if server.reachable}
        <StatusDot kind={server.key_works ? 'ok' : 'off'} />
        <span><strong>{server.name}</strong> · {serverLabel(server.type)} {server.version}</span>
        {#if server.key_works}
          <Badge kind="ok">Will ask the server to scan after each import</Badge>
        {:else if server.has_key}
          <Badge kind="warn">API key not working</Badge>
        {:else}
          <Badge>No API key</Badge>
        {/if}
      {:else if server.configured}
        <StatusDot kind="error" /><span>Can't reach the server. Importing still works.</span>
      {:else}
        <StatusDot kind="off" /><span>Not connected</span><Badge>Optional</Badge>
      {/if}
    </div>
    {#if server.url}<code>{server.url}</code>{/if}
    {#if server.too_old}
      <Notice kind="warning">
        <p>Navidrome {server.version} has no API keys. Update to 0.65 or newer so the companion can start scans. Until then Navidrome finds new albums on its own.</p>
      </Notice>
    {:else if server.has_key && server.key_error}
      <Notice kind="error"><p>{server.key_error}</p></Notice>
    {/if}
  </FormRow>

  <FormRow label="Connection" description="Jellyfin and Emby: create a key in Dashboard → API Keys. Navidrome 0.65 or newer: Players & API keys, on an admin account.">
    {#if formOpen}
      <form class="stack" onsubmit={connect}>
        <TextField label="Server address" placeholder="http://192.168.1.10:8096" bind:value={url} autocomplete="url" />
        <TextField label="API key" type="password" bind:value={key} autocomplete="off" />
        <div class="row">
          <Button type="submit" disabled={task.busy || !!missing} hint={missing}>{task.busy ? 'Connecting…' : 'Connect'}</Button>
          {#if editing}<Button variant="ghost" onclick={() => (editing = false)}>Cancel</Button>{/if}
          {#if server.configured && !editing}<Button variant="ghost" onclick={disconnect} disabled={task.busy}>Disconnect</Button>{/if}
        </div>
      </form>
    {:else}
      <div class="row">
        <Button variant="secondary" onclick={() => (editing = true)} disabled={task.busy}>Change</Button>
        <Button variant="ghost" onclick={disconnect} disabled={task.busy}>Disconnect</Button>
      </div>
    {/if}
    {#if task.error}<Notice kind="error">{task.error}</Notice>{/if}
  </FormRow>

  {#if server.key_works && server.mapping?.length}
    <FormRow label="Server folder" description="The server's name for your music folder, so only the new album is scanned.">
      <div class="stack">
        {#each server.mapping as m (m.library)}
          <Select label={server.mapping.length > 1 ? m.library : ''} value={m.folder} options={folderOptions}
            disabled={folderTask.busy} onchange={(e) => setFolder(m.library, e.currentTarget.value)} />
        {/each}
      </div>
      {#if folderTask.error}<Notice kind="error">{folderTask.error}</Notice>{/if}
    </FormRow>
  {/if}
</Panel>

<style>
  form { max-width: 460px; }
</style>
