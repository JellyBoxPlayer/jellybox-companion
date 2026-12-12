<script>
  import { api, serverLabel } from '../lib/api.js'
  import { Task } from '../lib/task.svelte.js'
  import { Badge, Button, FormRow, Notice, PageHeader, Panel, StatusDot, TextField } from '../lib/ui'

  let { info, onChange } = $props()
  let url = $state('')
  let editing = $state(false)
  const task = new Task()

  const server = $derived(info.server)

  function connect(e) {
    e.preventDefault()
    task.run(async () => {
      await api('POST', '/setup/server', { url })
      editing = false
      url = ''
      await onChange()
    })
  }

  const disconnect = () => task.run(async () => {
    await api('DELETE', '/setup/server')
    await onChange()
  })
</script>

<PageHeader title="Media server" description="Optional. Servers find new albums on their own." />

<Panel flush>
  <FormRow label="Status">
    <div class="row">
      {#if server.reachable}
        <StatusDot kind="ok" /><span><strong>{server.name}</strong> · {serverLabel(server.type)} {server.version}</span>
      {:else if server.configured}
        <StatusDot kind="error" /><span>Can't reach the server. Importing still works.</span>
      {:else}
        <StatusDot kind="off" /><span>Not connected</span><Badge>Optional</Badge>
      {/if}
    </div>
    {#if server.url}<code>{server.url}</code>{/if}
  </FormRow>

  <FormRow label="Server address" description="The address you open the server with in a browser. Jellyfin and Emby usually use port 8096, Navidrome 4533.">
    {#if editing || !server.configured}
      <form class="row" onsubmit={connect}>
        <TextField class="grow" placeholder="http://192.168.1.10:8096" aria-label="Server address" bind:value={url} autocomplete="url" required />
        <Button type="submit" disabled={task.busy || !url.trim()} hint={url.trim() ? '' : 'Type the server address first.'}>{task.busy ? 'Connecting…' : 'Connect'}</Button>
        {#if editing}<Button variant="ghost" onclick={() => (editing = false)}>Cancel</Button>{/if}
      </form>
    {:else}
      <div class="row">
        <Button variant="secondary" onclick={() => (editing = true)} disabled={task.busy}>Change address</Button>
        <Button variant="ghost" onclick={disconnect} disabled={task.busy}>Disconnect</Button>
      </div>
    {/if}
    {#if task.error}<Notice kind="error">{task.error}</Notice>{/if}
  </FormRow>
</Panel>

<style>
  form :global(.grow) { flex: 1; min-width: 220px; }
</style>
