<script>
  import { api } from '../lib/api.js'
  import { Task } from '../lib/task.svelte.js'
  import { Button, FormRow, Notice, PageHeader, Panel, Segmented, Select, Tabs } from '../lib/ui'

  let data = $state(null)
  let form = $state(null)
  let saved = $state('')
  let tab = $state('lossless')
  let done = $state('')
  const task = new Task()

  function use(settings) {
    saved = JSON.stringify(settings)
    form = JSON.parse(saved)
  }

  const keep = { value: 'keep', label: 'Keep as is' }
  const codecOptions = (codecs) => [keep, ...codecs.map((c) => ({ value: c.id, label: c.name }))]
  const codec = (id) => data?.codecs.find((c) => c.id === id)

  const losslessOptions = $derived(data ? codecOptions(data.codecs) : [])
  const lossyOptions = $derived(data ? codecOptions(data.codecs.filter((c) => !c.lossless)) : [])
  const losslessCodec = $derived(codec(form?.lossless.codec))
  const lossyCodec = $derived(codec(form?.lossy.codec))
  const bitrates = $derived(lossyCodec ? data.bitrates.filter((b) => b <= lossyCodec.max_kbps).map((b) => [String(b), `${b} kbps`]) : [])
  const changed = $derived(form && saved !== JSON.stringify(form))

  function pickLossless(id) {
    done = ''
    const c = codec(id)
    form.lossless = { codec: id, quality: c ? c.default : '' }
  }

  function pickLossy(id) {
    done = ''
    const c = codec(id)
    const current = Number(form.lossy.quality) || 256
    form.lossy = { codec: id, quality: c ? String(Math.min(current, c.max_kbps)) : '' }
  }

  const save = () => task.run(async () => {
    use((await api('PUT', '/setup/convert', form)).settings)
    done = 'Saved.'
  })

  task.run(async () => {
    data = await api('GET', '/setup/convert')
    use(data.settings)
  })
</script>

<PageHeader title="Conversion" />

{#if !form}
  {#if task.error}<Notice kind="error">{task.error}</Notice>{:else}<p class="muted">Loading…</p>{/if}
{:else}
  <Tabs tabs={[{ id: 'lossless', label: 'Lossless files' }, { id: 'lossy', label: 'Lossy files' }]} bind:value={tab} />

  <div class="body">
    <Panel flush>
      {#if tab === 'lossless'}
        <FormRow label="Format" description="FLAC, ALAC, WAV, APE, WavPack and disc images.">
          <div><Segmented label="Format" options={losslessOptions} value={form.lossless.codec} onchange={pickLossless} /></div>
          {#if form.lossless.codec === 'keep'}
            <p class="muted small note">FLAC and ALAC stay as they are. Everything else becomes FLAC.</p>
          {/if}
        </FormRow>
        {#if losslessCodec && losslessCodec.qualities.length > 1}
          <FormRow label={losslessCodec.lossless ? 'Compression' : 'Quality'}>
            <Select bind:value={form.lossless.quality} aria-label="Quality" options={losslessCodec.qualities.map((q) => [q.id, q.label])} />
          </FormRow>
        {/if}
      {:else}
        <FormRow label="Format" description="MP3, AAC, Opus and Vorbis.">
          <div><Segmented label="Format" options={lossyOptions} value={form.lossy.codec} onchange={pickLossy} /></div>
        </FormRow>
        {#if lossyCodec}
          <FormRow label="Bitrate" description="Files already below this keep their own bitrate.">
            <Select bind:value={form.lossy.quality} aria-label="Bitrate" options={bitrates} />
          </FormRow>
        {/if}
      {/if}
    </Panel>

    {#if tab === 'lossless' && losslessCodec && !losslessCodec.lossless}
      <Notice kind="warning">Lossless files will be converted to {losslessCodec.name}. The originals aren't kept.</Notice>
    {/if}
    {#if tab === 'lossy' && lossyCodec}
      <Notice kind="warning">Re-encoding lossy files loses quality.</Notice>
    {/if}

    {#if task.error}<Notice kind="error">{task.error}</Notice>{/if}
    <div class="row">
      <Button onclick={save} disabled={task.busy || !changed} hint={changed ? '' : 'Nothing has changed yet.'}>{task.busy ? 'Saving…' : 'Save'}</Button>
      {#if changed}<Button variant="ghost" onclick={() => (form = JSON.parse(saved))} disabled={task.busy}>Undo changes</Button>{/if}
      {#if done && !changed}<span class="muted small">{done}</span>{/if}
    </div>
  </div>
{/if}

<style>
  .body { margin-top: 1rem; display: flex; flex-direction: column; gap: 1rem; }
  .note { margin: 0; }
</style>
