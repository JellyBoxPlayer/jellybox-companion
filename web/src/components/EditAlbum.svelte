<script>
  import { untrack } from 'svelte'
  import { api } from '../lib/api.js'
  import { shownOf, trackNumber } from '../lib/album.js'
  import { Task } from '../lib/task.svelte.js'
  import { Button, Notice, Select, TextField } from '../lib/ui'

  let { album, jobId, index, onClose } = $props()

  const shown = untrack(() => shownOf(album))
  const path = $derived(`/jobs/${jobId}/albums/${index}`)
  let title = $state(shown.title || '')
  let artist = $state(shown.artist || '')
  let year = $state(shown.year || '')
  let genre = $state(shown.genre || '')
  let tracks = $state(shown.tracks.map((t) => ({ title: t.title || '', artist: t.artist || '', number: t.number, disc: t.disc })))
  const current = $derived(album.sheet?.encoding || 'UTF-8')
  let encoding = $state(untrack(() => current))
  const task = new Task()

  const encodings = [
    ['UTF-8', 'Unicode (UTF-8)'],
    ['windows-1251', 'Cyrillic (Windows-1251)'],
    ['koi8-r', 'Cyrillic (KOI8-R)'],
    ['windows-1252', 'Western (Windows-1252)'],
    ['windows-1250', 'Central European (Windows-1250)'],
    ['windows-1253', 'Greek (Windows-1253)'],
    ['windows-1254', 'Turkish (Windows-1254)'],
    ['shift_jis', 'Japanese (Shift JIS)'],
    ['euc-jp', 'Japanese (EUC-JP)'],
    ['gbk', 'Chinese Simplified (GBK)'],
    ['big5', 'Chinese Traditional (Big5)'],
    ['euc-kr', 'Korean (EUC-KR)'],
  ]
  const encodingOptions = $derived(
    encodings.some(([v]) => v.toLowerCase() === current.toLowerCase()) ? encodings : [[current, current], ...encodings]
  )
  const hasCue = $derived(!!album.cue && !!album.sheet)

  const blocked = $derived(
    !title.trim() ? 'The album needs a title.'
    : !artist.trim() ? 'The album needs an artist.'
    : year.trim() && !/^\d{4}$/.test(year.trim()) ? 'The year must be four digits, like 1994.'
    : ''
  )

  const runAndClose = (fn) => task.run(async () => {
    await fn()
    onClose()
  })

  const save = (e) => {
    e.preventDefault()
    runAndClose(() => api('PUT', `${path}/edits`, {
      title, artist, year: year.trim(), genre,
      tracks: tracks.map((t) => ({ title: t.title, artist: t.artist })),
    }))
  }
  const reset = () => runAndClose(() => api('DELETE', `${path}/edits`))
  const changeEncoding = () => runAndClose(() => api('POST', `${path}/encoding`, { encoding }))
</script>

<form class="edit stack" onsubmit={save}>
  {#if hasCue}
    <div class="row enc">
      <Select label="Cue text encoding" inline size="sm" bind:value={encoding} options={encodingOptions} disabled={task.busy} />
      <Button variant="secondary" size="sm" disabled={task.busy || encoding === current} onclick={changeEncoding}
        hint={encoding === current ? 'Pick another encoding first. Use this when the titles show strange characters.' : ''}>Read again</Button>
    </div>
  {/if}

  <div class="grid">
    <TextField label="Album" bind:value={title} />
    <TextField label="Album artist" bind:value={artist} />
    <TextField label="Year" inputmode="numeric" maxlength="4" bind:value={year} />
    <TextField label="Genre" bind:value={genre} />
  </div>

  <div class="tracks">
    {#each tracks as t, i (i)}
      <div class="track">
        <span class="num muted">{trackNumber(shown, t)}</span>
        <TextField size="sm" aria-label="Title of track {t.number}" placeholder="Title" bind:value={t.title} />
        <TextField size="sm" aria-label="Artist of track {t.number}" placeholder="Artist" bind:value={t.artist} />
      </div>
    {/each}
  </div>

  {#if task.error}<Notice kind="error">{task.error}</Notice>{/if}
  <div class="row">
    <Button type="submit" disabled={task.busy || !!blocked} hint={blocked}>{task.busy ? 'Saving…' : 'Save'}</Button>
    <Button variant="secondary" onclick={onClose} disabled={task.busy}>Cancel</Button>
    {#if album.edits}<Button variant="ghost" onclick={reset} disabled={task.busy}>Undo my changes</Button>{/if}
  </div>
</form>

<style>
  .edit { border-top: 1px solid rgba(var(--ink), 0.06); padding-top: 0.75rem; }
  .enc { gap: 0.6rem; }
  .grid { display: grid; grid-template-columns: 2fr 2fr 1fr 1.4fr; gap: 0.6rem; }
  .tracks { display: flex; flex-direction: column; gap: 0.35rem; }
  .track { display: grid; grid-template-columns: 2.5rem 3fr 2fr; gap: 0.5rem; align-items: center; }
  .num { text-align: right; font-variant-numeric: tabular-nums; font-size: 0.9rem; }
  @media (max-width: 640px) {
    .grid { grid-template-columns: 1fr 1fr; }
    .track { grid-template-columns: 2rem 1fr; }
    .track > :global(:last-child) { grid-column: 2; }
  }
</style>
