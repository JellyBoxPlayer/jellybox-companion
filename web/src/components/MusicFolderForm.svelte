<script>
  import { api, formatBytes } from '../lib/api.js'
  import { Task } from '../lib/task.svelte.js'
  import Problems from './Problems.svelte'
  import FolderBrowser from './FolderBrowser.svelte'
  import { Badge, Button, Notice, TextField } from '../lib/ui'

  let { info, onSaved, firstRun = false } = $props()
  let setup = $state(null)
  let path = $state('')
  let check = $state(null)
  let browsing = $state(false)
  const task = new Task()

  async function load() {
    try {
      setup = await api('GET', '/setup')
      if (!setup.from_start && setup.libraries[0]?.path) path = setup.libraries[0].path
    } catch (e) {
      task.error = e.message
    }
  }

  async function checkPath(p) {
    path = p
    browsing = false
    check = null
    if (!p.trim()) return
    try {
      check = await api('POST', '/setup/check', { path: p.trim() })
    } catch (e) {
      task.error = e.message
    }
  }

  const save = () => task.run(async () => {
    const res = await api('PUT', '/setup/libraries', { paths: [path.trim()] })
    check = res.results[0]
    if (res.saved) await onSaved()
  })

  const ffmpegMissing = $derived(setup && (!setup.tools.ffmpeg || !setup.tools.ffprobe))
  const saveBlocked = $derived(
    ffmpegMissing ? 'Install ffmpeg first (see the message above), then restart the companion.'
    : !path.trim() ? 'Pick your music folder first: type its path or use Browse….'
    : check && !check.ok ? 'This folder can\'t be used yet. Fix the problems shown above, then press Check.'
    : ''
  )
  const ready = $derived(setup && setup.libraries.every((l) => l.ok) && !ffmpegMissing)

  load()
</script>

<div class="stack">
  {#if !setup}
    <p class="muted">Checking…</p>
  {:else}
    {#if ffmpegMissing}
      <Notice kind="error" fix={setup.install === 'docker'
        ? 'Use the official jellybox-companion image, which includes ffmpeg.'
        : 'Install ffmpeg (for example with your package manager, or from ffmpeg.org), or start the companion with --ffmpeg /path/to/ffmpeg. Then restart the companion.'}>
        <p>ffmpeg isn't installed, and the companion needs it to read and convert audio.</p>
      </Notice>
    {/if}

    {#if setup.from_start}
      <p>Set when the companion was started (<code>LIBRARY</code>):</p>
      {#each setup.libraries as lib}
        <div class="folder">
          <div class="row"><code>{lib.path || '(empty)'}</code>
            {#if lib.ok}<Badge kind="ok">Ready</Badge>{:else}<Badge kind="error">Needs attention</Badge>{/if}
          </div>
          <Problems problems={lib.problems} />
        </div>
      {/each}
      {#if !ready}
        <p class="muted small">Fix the setting where the companion is started, restart it, then reload this page.</p>
        <div><Button variant="secondary" onclick={load}>Check again</Button></div>
      {:else if firstRun}
        <div><Button onclick={onSaved}>Continue</Button></div>
      {/if}
    {:else}
      {#each setup.libraries.filter((l) => l.path && !l.ok) as lib}
        <div class="folder">
          <div class="row"><code>{lib.path}</code><Badge kind="error">Needs attention</Badge></div>
          <Problems problems={lib.problems} />
        </div>
      {/each}

      <div class="row path">
        <TextField label="Folder path" class="grow" placeholder={setup.install === 'docker' ? '/music' : '/srv/music'} bind:value={path} />
        <Button variant="secondary" onclick={() => checkPath(path)} disabled={!path.trim()} hint="Type a folder path or use Browse… first.">Check</Button>
        <Button variant="secondary" onclick={() => (browsing = !browsing)}>{browsing ? 'Close' : 'Browse…'}</Button>
      </div>

      {#if browsing}<FolderBrowser onPick={checkPath} />{/if}

      {#if check}
        <div class="folder">
          <div class="row">
            <code>{check.path}</code>
            {#if check.ok}<Badge kind="ok">Looks good</Badge>{:else}<Badge kind="error">Can't use this yet</Badge>{/if}
            {#if check.ok}<span class="muted small">{check.audio_files >= 50 ? '50+' : check.audio_files} music files · {formatBytes(check.free_bytes)} free</span>{/if}
          </div>
          <Problems problems={check.problems} />
        </div>
      {/if}

      {#if task.error}<Notice kind="error">{task.error}</Notice>{/if}
      <div class="row">
        <Button onclick={save} disabled={task.busy || !!saveBlocked} hint={saveBlocked}>{task.busy ? 'Saving…' : 'Save'}</Button>
      </div>
    {/if}
  {/if}
</div>

<style>
  .folder { display: flex; flex-direction: column; gap: 0.5rem; }
  .path { align-items: flex-end; }
  .path :global(.grow) { flex: 1; min-width: 200px; }
</style>
