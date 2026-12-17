<script>
  import { api } from '../lib/api.js'
  import { Task } from '../lib/task.svelte.js'
  import { Badge, Button, Checkbox, FormRow, Notice, PageHeader, Panel, StatusDot, TextField } from '../lib/ui'

  let status = $state(null)
  let loadError = $state('')
  let key = $state('')
  let url = $state('')
  let handoff = $state('')
  let handoffAs = $state('')
  let downloads = $state([])
  let paused = $state(false)
  let editing = $state(false)
  const task = new Task()

  const formOpen = $derived(editing || !status?.configured)

  async function load() {
    try {
      status = await api('GET', '/setup/lidarr')
      loadError = ''
      url = status.url || ''
      handoff = status.manual_handoff || ''
      handoffAs = status.manual_handoff_as || ''
      downloads = status.downloads.map((d) => ({ ...d }))
      paused = !!status.disabled
    } catch (e) {
      loadError = e.message
    }
  }

  const body = () => ({
    url: url.trim(),
    key: key.trim(),
    handoff: handoff.trim(),
    handoff_as: handoffAs.trim(),
    downloads: downloads.filter((d) => d.lidarr.trim() && d.local.trim()),
    disabled: paused,
  })

  function connect(e) {
    e.preventDefault()
    task.run(async () => {
      status = await api('PUT', '/setup/lidarr', body())
      key = ''
      editing = false
      url = status.url || ''
    })
  }

  const save = () => task.run(async () => {
    status = await api('PUT', '/setup/lidarr', body())
  })

  const disconnect = () => task.run(async () => {
    await api('DELETE', '/setup/lidarr')
    key = ''
    await load()
  })

  const setPaused = (value) => {
    paused = value
    save()
  }

  load()
</script>

<PageHeader title="Lidarr" icon="lidarr" description="Optional. Lidarr can't import single-file rips with a cue sheet. The companion picks those up from Lidarr's queue, splits them, and hands the tracks back to Lidarr." />

{#if loadError}
  <Notice kind="error">{loadError}</Notice>
{:else if !status}
  <p class="muted">Loading…</p>
{:else}
  <Panel flush>
    <FormRow label="Status">
      <div class="row">
        {#if status.reachable}
          <StatusDot kind={status.handoff && !status.disabled ? 'ok' : 'off'} />
          <span><strong>Lidarr</strong> {status.version}</span>
          {#if status.disabled}
            <Badge>Paused</Badge>
          {:else if status.handoff}
            <Badge kind="ok">Watching the queue</Badge>
          {:else}
            <Badge kind="warn">No hand-off folder</Badge>
          {/if}
        {:else if status.configured}
          <StatusDot kind="error" /><span>Can't reach Lidarr.</span>
        {:else}
          <StatusDot kind="off" /><span>Not connected</span>
        {/if}
      </div>
      {#if status.url}<code>{status.url}</code>{/if}
      {#if status.error}<Notice kind="error"><p>{status.error}</p></Notice>{/if}
      {#if status.handoff?.auto}
        <p class="muted small">Split albums go through your music folder, which Lidarr sees as <code>{status.handoff.lidarr.replace(/[\\/]\.jellybox-import[\\/]lidarr$/, '')}</code>. Nothing else to set up.</p>
      {:else if status.handoff}
        <p class="muted small">Split albums go through <code>{status.handoff.local}</code> (Lidarr: <code>{status.handoff.lidarr}</code>).</p>
      {:else if status.reachable && status.handoff_error}
        <Notice kind="warning">
          <p>None of Lidarr's root folders{#if status.root_folders?.length} ({status.root_folders.join(', ')}){/if} is the companion's music folder, so there is no folder both can see.</p>
          <p>Use the same music folder for Lidarr and the companion, or set a hand-off folder under Advanced.</p>
        </Notice>
      {/if}
      {#if status.missing_download}
        <Notice kind="warning">
          <p>The companion can't see Lidarr's download <code>{status.missing_download}</code>.</p>
          <p>Add your download folder to the companion, for example <code>- /srv/downloads:/downloads:ro</code> under <code>volumes</code>. It finds the downloads inside on its own.</p>
        </Notice>
      {/if}
      {#if status.skipped?.length}
        <Notice kind="info">
          <p>Lidarr couldn't import these, and the companion left them alone:</p>
          <ul class="skipped">
            {#each status.skipped as s (s.download_id)}
              <li><strong>{s.title}</strong>: {s.reason}</li>
            {/each}
          </ul>
        </Notice>
      {/if}
    </FormRow>

    <FormRow label="Connection" description="Lidarr: Settings → General → API Key. The companion looks for Lidarr at the usual addresses; type one only if it doesn't find it.">
      {#if formOpen}
        <form class="stack" onsubmit={connect}>
          <TextField label="API key" type="password" bind:value={key} autocomplete="off"
            placeholder={status.has_key ? 'Saved; paste a new one to change it' : ''} />
          <TextField label="Address (optional)" placeholder="Found automatically" bind:value={url} autocomplete="url" />
          <div class="row">
            <Button type="submit" disabled={task.busy || (!key.trim() && !status.has_key)} hint={!key.trim() && !status.has_key ? 'Paste the API key first.' : ''}>
              {task.busy ? 'Connecting…' : 'Connect'}
            </Button>
            {#if editing}<Button variant="ghost" onclick={() => (editing = false)}>Cancel</Button>{/if}
          </div>
        </form>
      {:else}
        <div class="row">
          <Button variant="secondary" onclick={() => (editing = true)} disabled={task.busy}>Change</Button>
          <Button variant="ghost" onclick={disconnect} disabled={task.busy}>Disconnect</Button>
          <Checkbox label="Pause" checked={paused} disabled={task.busy} onchange={(e) => setPaused(e.currentTarget.checked)} />
        </div>
      {/if}
      {#if task.error}<Notice kind="error">{task.error}</Notice>{/if}
    </FormRow>

    {#if status.configured}
      <FormRow label="Advanced" description="Only needed when Lidarr and the companion see folders under different paths and the automatic checks above don't work.">
        <details open={!!(status.manual_handoff || status.downloads.length)}>
          <summary>Folders</summary>
          <div class="stack">
            <div class="pair">
              <TextField label="Hand-off folder (companion)" placeholder="Your music folder" bind:value={handoff} />
              <TextField label="Same folder in Lidarr" placeholder="Same path" bind:value={handoffAs} />
            </div>
            {#each downloads as d, i}
              <div class="pair">
                <TextField label="Downloads in Lidarr" placeholder="/data/torrents" bind:value={d.lidarr} />
                <TextField label="Same folder in the companion" placeholder="/downloads" bind:value={d.local} />
                <Button variant="ghost" onclick={() => downloads.splice(i, 1)}>Remove</Button>
              </div>
            {/each}
            <div class="row">
              <Button variant="secondary" onclick={() => downloads.push({ lidarr: '', local: '' })}>Add download folder</Button>
              <Button onclick={save} disabled={task.busy}>{task.busy ? 'Saving…' : 'Save'}</Button>
            </div>
          </div>
        </details>
      </FormRow>
    {/if}
  </Panel>
{/if}

<style>
  form { max-width: 460px; }
  .skipped { margin: 0.4rem 0 0; padding-left: 1.2rem; }
  .skipped li + li { margin-top: 0.2rem; }
  .pair { display: flex; gap: 0.5rem; align-items: flex-end; flex-wrap: wrap; }
  .pair :global(.field) { flex: 1 1 200px; }
  summary { cursor: pointer; margin-bottom: 0.75rem; color: var(--softer); }
  p.small { margin: 0.5rem 0 0; }
</style>
