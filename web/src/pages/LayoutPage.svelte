<script>
  import { api } from '../lib/api.js'
  import { Task } from '../lib/task.svelte.js'
  import { Button, FormRow, Notice, PageHeader, Panel, RadioCard, Select, TextField } from '../lib/ui'

  let data = $state(null)
  let form = $state(null)
  let saved = $state('')
  let preview = $state(null)
  let done = $state('')
  let folderInput = $state(null)
  let fileInput = $state(null)
  let timer
  const task = new Task()

  const discModes = [
    ['folder', 'Disc 1/, Disc 2/ folders'],
    ['cd', 'CD1/, CD2/ folders'],
    ['prefix', 'In the file name: 1-01 - Title'],
  ]

  function use(layout) {
    saved = JSON.stringify(layout)
    form = JSON.parse(saved)
  }

  function insert(target, name) {
    const input = target === 'folder' ? folderInput : fileInput
    const token = '{' + name + '}'
    const value = form[target]
    const start = input?.selectionStart ?? value.length
    const end = input?.selectionEnd ?? value.length
    form[target] = value.slice(0, start) + token + value.slice(end)
    requestAnimationFrame(() => {
      input?.focus()
      input?.setSelectionRange(start + token.length, start + token.length)
    })
  }

  function pick(id) {
    const p = data.presets.find((x) => x.id === (id === 'custom' ? form.preset : id))
    form = { ...form, preset: id, folder: p ? p.folder : form.folder, file: p ? p.file : form.file }
  }

  $effect(() => {
    if (!form) return
    const body = { ...form }
    if (JSON.stringify(body) !== saved) done = ''
    clearTimeout(timer)
    timer = setTimeout(async () => {
      try {
        preview = await api('POST', '/setup/layout/preview', body)
      } catch (e) {
        preview = { ok: false, error: e.message }
      }
    }, 250)
  })

  const save = () => task.run(async () => {
    use((await api('PUT', '/setup/layout', form)).layout)
    done = 'Saved. New imports use this layout.'
  })

  const changed = $derived(form && saved !== JSON.stringify(form))
  const saveBlocked = $derived(
    !form ? '' : preview && !preview.ok ? preview.error : !changed ? 'Nothing has changed yet.' : ''
  )

  task.run(async () => {
    data = await api('GET', '/setup/layout')
    use(data.layout)
    preview = { ok: true, examples: data.examples }
  })
</script>

{#snippet chips(level, name, target)}
  <div class="chips">
    <span class="level">{name}</span>
    <div class="list">
      {#each data.fields.filter((f) => f.level === level) as f}
        <button type="button" class="chip" title={f.help} onclick={() => insert(target, f.name)}>
          <code>{'{' + f.name + '}'}</code>{#if f.example}<span>{f.example}</span>{/if}
        </button>
      {/each}
    </div>
  </div>
{/snippet}

<PageHeader title="Folder layout" description="Albums already in your music folder are never moved." />

{#if !form}
  {#if task.error}<Notice kind="error">{task.error}</Notice>{:else}<p class="muted">Loading…</p>{/if}
{:else}
  <Panel flush>
    <FormRow label="Layout">
      <div class="presets" role="radiogroup" aria-label="Folder layout">
        {#each data.presets as p}
          <RadioCard title={p.name} selected={form.preset === p.id} onclick={() => pick(p.id)}>
            <code>{p.examples[0].paths[0]}</code>
          </RadioCard>
        {/each}
        <RadioCard title="Custom" selected={form.preset === 'custom'} onclick={() => pick('custom')}>
          <span class="muted small">Your own templates</span>
        </RadioCard>
      </div>
    </FormRow>

    {#if form.preset === 'custom'}
      <FormRow label="Templates" description={'Fields go in {…}. A part in […] is left out when a field in it is empty. Use \\[ for a real bracket.'}>
        <TextField label="Album folder" spellcheck="false" bind:value={form.folder} bind:ref={folderInput} />
        {#each [['artist', 'Artist'], ['album', 'Album']] as [level, name]}
          {@render chips(level, name, 'folder')}
        {/each}
        <TextField label="File name" spellcheck="false" bind:value={form.file} bind:ref={fileInput} />
        {@render chips('track', 'Track', 'file')}
      </FormRow>
    {/if}

    <FormRow label="Several discs" description="Where tracks of a multi-disc album go.">
      <Select bind:value={form.disc} options={discModes} aria-label="Several discs" />
    </FormRow>

    <FormRow label="Various artists" description="Folder name used for compilations credited to Various Artists.">
      <TextField bind:value={form.various} aria-label="Various artists folder" />
    </FormRow>

    <FormRow label="Preview">
      {#if preview && !preview.ok}
        <Notice kind="error">{preview.error}</Notice>
      {:else if preview}
        <div class="examples">
          {#each preview.examples as e}
            <div><span class="muted small">{e.label}</span><code>{e.paths[0]}</code></div>
          {/each}
        </div>
      {/if}
    </FormRow>
  </Panel>

  <div class="savebar">
    {#if task.error}<Notice kind="error">{task.error}</Notice>{/if}
    <div class="row">
      <Button onclick={save} disabled={task.busy || !!saveBlocked} hint={saveBlocked}>{task.busy ? 'Saving…' : 'Save'}</Button>
      {#if changed}<Button variant="ghost" onclick={() => (form = JSON.parse(saved))} disabled={task.busy}>Undo changes</Button>{/if}
      {#if done}<span class="muted small">{done}</span>{/if}
    </div>
  </div>
{/if}

<style>
  .presets { display: grid; grid-template-columns: repeat(auto-fill, minmax(220px, 1fr)); gap: 0.5rem; }
  .examples { display: flex; flex-direction: column; gap: 0.5rem; }
  .examples div { display: flex; flex-direction: column; align-items: flex-start; gap: 0.15rem; }
  .savebar { margin-top: 1rem; display: flex; flex-direction: column; gap: 0.75rem; }
  .chips { display: grid; grid-template-columns: 52px 1fr; gap: 0.35rem; align-items: start; margin-top: -0.2rem; }
  .level { font-size: 12px; color: var(--dim); line-height: 26px; }
  .list { display: flex; flex-wrap: wrap; gap: 0.35rem; }
  .chip {
    display: inline-flex;
    align-items: center;
    gap: 0.35rem;
    height: 26px;
    padding: 0 0.5rem;
    border: 1px solid var(--line);
    border-radius: 4px;
    background: rgba(var(--ink), 0.03);
    color: var(--soft);
    font: inherit;
    font-size: 12px;
    cursor: pointer;
  }
  .chip:hover { border-color: var(--primary); background: var(--primary-soft); }
  .chip code { background: none; padding: 0; color: var(--text); }
  .chip span { color: var(--dim); }
</style>
