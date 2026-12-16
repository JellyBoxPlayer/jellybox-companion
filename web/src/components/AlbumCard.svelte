<script>
  import { api } from '../lib/api.js'
  import { canAdd, shownOf } from '../lib/album.js'
  import { Task } from '../lib/task.svelte.js'
  import { Badge, Button, Checkbox, Notice, Progress, Select, StatusDot } from '../lib/ui'
  import AlbumSummary from './AlbumSummary.svelte'
  import Cover from './Cover.svelte'
  import EditAlbum from './EditAlbum.svelte'
  import ReleasePicker from './ReleasePicker.svelte'

  let { album, jobId, index, libraries = [], lidarr = false } = $props()
  let editing = $state(false)
  let picking = $state(false)
  let target = $state('')
  const task = new Task()
  const match = new Task()

  const path = $derived(`/jobs/${jobId}/albums/${index}`)
  const m = $derived(album.match)
  const editable = $derived(canAdd(album))
  const duplicate = $derived(editable && album.existing && !album.matching)
  const single = $derived(shownOf(album).release_type === 'single')
  const working = $derived(['queued', 'processing', 'placing'].includes(album.state))
  const releaseLine = $derived(m?.release ? [m.release.date, m.release.country, m.release.label, m.release.format].filter(Boolean).join(' · ') : '')
  const addBlocked = $derived(
    task.busy ? ''
    : album.matching ? 'Looking this album up on MusicBrainz first. It takes a few seconds.'
    : !libraries.length ? 'No music folder is set. The companion\'s admin needs to pick one under Settings.'
    : ''
  )

  const setMatch = (body) => match.run(async () => {
    await api('POST', `${path}/match`, body)
    picking = false
  })

  const add = (mode) => task.run(() => api('POST', `${path}/add`, { library: target || libraries[0], ...(mode ? { duplicate: mode } : {}) }))
  const skip = () => task.run(() => api('POST', `${path}/skip`))
  const setSingle = (value) => match.run(() => api('PUT', `${path}/single`, { single: value }))
</script>

<div class="album">
  <div class="head">
    <Cover {jobId} {index} rev={album.cover_rev || 0} size={72} />
    <AlbumSummary {album} />
    <div class="status">
      {#if album.state === 'done'}
        <Badge kind="ok">{lidarr ? 'Converted for Lidarr' : album.replaced ? 'Replaced' : 'Added'}</Badge>
      {:else if album.state === 'skipped'}
        <Badge>Skipped</Badge>
      {:else if editable && !duplicate}
        <Button onclick={() => add(album.on_duplicate)} disabled={task.busy || !!addBlocked} hint={addBlocked} hintAlign="end">
          {album.state ? 'Try again' : task.busy ? 'Adding…' : 'Add to library'}
        </Button>
      {/if}
    </div>
  </div>

  <dl class="facts">
    <dt>MusicBrainz</dt>
    <dd>
      {#if album.matching}
        <span class="row"><StatusDot kind="busy" />Looking it up…</span>
      {:else if m?.release}
        <a href="https://musicbrainz.org/release/{m.release.id}" target="_blank" rel="noreferrer">{releaseLine || 'View release'}</a>
        {#if !album.use_match}<span class="muted">{' · '}not used, your own tags are</span>{/if}
      {:else if m}
        <span class="muted">{m.message}</span>
      {:else}
        <span class="muted">Not looked up</span>
      {/if}
    </dd>
    {#if album.state === 'done' && !lidarr}
      <dt>Added as</dt>
      <dd><code>{album.placed}</code>{#if album.replaced}<span class="muted">{' · '}replaced the old copy</span>{/if}</dd>
      {#if album.rescan}
        <dt>Media server</dt>
        <dd class:muted={!album.rescan_error} class:warn={album.rescan_error}>{album.rescan}</dd>
      {/if}
    {:else if album.folder && !album.state && !lidarr}
      <dt>Goes to</dt>
      <dd><code>{album.folder}</code>{#if album.merged_into}<span class="muted">{' · '}into your existing <code>{album.merged_into}/</code> folder</span>{/if}</dd>
    {/if}
    {#if album.edits}
      <dt>Edits</dt>
      <dd class="muted">Your changes are used</dd>
    {/if}
  </dl>

  {#if duplicate}
    <Notice kind="warning">
      <p>This album is already in your music folder as <code>{album.existing}</code>.</p>
      <div class="row" style="margin-top:0.6rem">
        <Button size="sm" onclick={() => add('replace')} disabled={task.busy || !!addBlocked} hint={addBlocked}>Replace it</Button>
        <Button size="sm" variant="secondary" onclick={() => add('another')} disabled={task.busy || !!addBlocked} hint={addBlocked}>Add another copy</Button>
        <Button size="sm" variant="ghost" onclick={skip} disabled={task.busy}>Skip</Button>
      </div>
    </Notice>
  {/if}

  {#if working}
    <div class="stack" style="gap:0.35rem">
      <div class="muted small">
        {#if album.state === 'queued'}Waiting for the previous album to finish…
        {:else if album.state === 'processing'}Converting and tagging… {Math.round((album.progress || 0) * 100)}%
        {:else if lidarr}Handing the album to Lidarr…
        {:else}Copying into your music folder…{/if}
      </div>
      <Progress value={album.state === 'processing' ? album.progress || 0 : null} />
    </div>
  {/if}

  {#if album.state === 'failed' && album.error}<Notice kind="error">{album.error}</Notice>{/if}
  {#if album.state === 'waiting_library' && album.error}<Notice kind="warning" fix={album.fix}><p>{album.error}</p></Notice>{/if}
  {#if task.error}<Notice kind="error">{task.error}</Notice>{/if}
  {#each [...(album.warnings || []), ...(album.notes || [])] as w}<Notice kind="warning">{w}</Notice>{/each}

  {#if editing}
    <EditAlbum {album} {jobId} {index} onClose={() => (editing = false)} />
  {:else}
    <div class="toolbar">
      {#if editable && !album.matching}
        <Button variant="ghost" size="sm" onclick={() => (editing = true)}>Edit details</Button>
        {#if m}
          <Button variant="ghost" size="sm" onclick={() => (picking = !picking)}>{picking ? 'Cancel' : 'Use a different release'}</Button>
          {#if m.status === 'error'}<Button variant="ghost" size="sm" disabled={match.busy} onclick={() => setMatch({ again: true })}>Look up again</Button>{/if}
        {/if}
      {/if}
      <span class="spacer"></span>
      {#if editable && !album.matching}
        <Checkbox label="Single" checked={single} disabled={match.busy} onchange={(e) => setSingle(e.currentTarget.checked)} />
      {/if}
      {#if editable && !album.matching && m?.preview}
        <Checkbox label="Use MusicBrainz info" checked={album.use_match} disabled={match.busy} onchange={(e) => setMatch({ use: e.currentTarget.checked })} />
      {/if}
      {#if !album.state && libraries.length > 1}
        <Select label="Add to" inline size="sm" bind:value={target} options={libraries} />
      {/if}
    </div>
    {#if picking}<ReleasePicker busy={match.busy} onPick={(release) => setMatch({ release })} />{/if}
    {#if match.error}<Notice kind="error">{match.error}</Notice>{/if}
  {/if}
</div>

<style>
  .warn { color: var(--warn); }
  .album { display: flex; flex-direction: column; gap: 0.75rem; padding: 1rem 1.25rem; border-bottom: 1px solid var(--line); }
  .album:last-of-type { border-bottom: 0; }
  .head { display: flex; gap: 1rem; align-items: flex-start; }
  .status { flex: none; }
  .facts { display: grid; grid-template-columns: 110px 1fr; gap: 0.3rem 1rem; margin: 0; font-size: 13px; }
  dt { color: var(--dim); }
  dd { margin: 0; min-width: 0; overflow-wrap: anywhere; }
  dd a { color: var(--softer); }
  .toolbar { display: flex; align-items: center; gap: 0.25rem; flex-wrap: wrap; margin: 0 -0.6rem -0.35rem; }
  .spacer { flex: 1; }
  @media (max-width: 560px) {
    .head { flex-wrap: wrap; }
    .status { width: 100%; }
    .facts { grid-template-columns: 1fr; gap: 0.1rem; }
    dt { margin-top: 0.4rem; }
  }
</style>
