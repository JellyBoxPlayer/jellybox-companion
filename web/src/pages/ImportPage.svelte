<script>
  import { formatBytes } from '../lib/api.js'
  import { filesFromDrop, filesFromInput } from '../lib/upload.js'
  import { store, startUpload, removeJob, isFinished } from '../lib/jobs.svelte.js'
  import { Button, Icon, Notice, PageHeader, Panel, Progress } from '../lib/ui'
  import JobCard from '../components/JobCard.svelte'

  let { info } = $props()
  let dragging = $state(false)
  let fileInput, folderInput

  const active = $derived(store.jobs.filter((j) => !isFinished(j)))

  async function onDrop(e) {
    e.preventDefault()
    dragging = false
    startUpload(await filesFromDrop(e.dataTransfer))
  }

  function pick(input) {
    startUpload(filesFromInput(input.files))
    input.value = ''
  }
</script>

<svelte:window ondragover={(e) => e.preventDefault()} ondrop={(e) => e.preventDefault()} />

<PageHeader title="Import" />
<input bind:this={fileInput} type="file" multiple hidden onchange={() => pick(fileInput)} />
<input bind:this={folderInput} type="file" webkitdirectory hidden onchange={() => pick(folderInput)} />

<div class="drop" class:dragging role="region" aria-label="Drop music here"
  ondragover={(e) => { e.preventDefault(); dragging = true }}
  ondragleave={(e) => { if (!e.currentTarget.contains(e.relatedTarget)) dragging = false }}
  ondrop={(e) => { e.stopPropagation(); onDrop(e) }}>
  <span class="drop-icon"><Icon name="music" size={24} /></span>
  <div class="drop-text">
    <div class="drop-title">{dragging ? 'Drop to upload' : 'Drop music to this area'}</div>
    <div class="muted small">Folders, zip/rar/7z archives, loose tracks, or a disc image with its <code>.cue</code> file.</div>
  </div>
  <div class="drop-actions">
    <Button variant="secondary" onclick={() => fileInput.click()}>Choose files</Button>
    <Button onclick={() => folderInput.click()}><Icon name="import" size={16} />Choose folder</Button>
  </div>
</div>

{#if store.error}<div class="gap"><Notice kind="error">{store.error}</Notice></div>{/if}

{#if store.batches.length}
  <div class="gap">
    <Panel title="Uploading" flush>
      {#each store.batches as b (b.id)}
        {@const sent = b.sent.reduce((a, n) => a + n, 0)}
        <div class="upload">
          <div class="row">
            <strong class="grow">{b.label}</strong>
            <span class="muted small">{b.done}/{b.count} files · {formatBytes(sent)} of {formatBytes(b.total)}</span>
          </div>
          <Progress value={b.total ? sent / b.total : 0} />
          {#if b.error}<Notice kind="error">{b.error} Drop the same files again to continue where it stopped.</Notice>{/if}
        </div>
      {/each}
    </Panel>
  </div>
{/if}

<div class="jobs">
  {#each active as job (job.id)}
    <JobCard {job} libraries={info.libraries || []} onRemove={() => removeJob(job)} />
  {/each}
</div>

<style>
  .drop {
    display: flex;
    align-items: center;
    gap: 1rem;
    flex-wrap: wrap;
    min-height: 152px;
    padding: 1rem 1.5rem;
    border: 1px solid transparent;
    box-shadow: var(--elevation);
    border-radius: var(--r-md);
    background: color-mix(in srgb, var(--primary) 5%, var(--surface-raised));
    color: var(--muted);
    transition: border-color 0.15s, background 0.15s, box-shadow 0.15s;
  }
  :global([data-theme='leica']) .drop:not(.dragging) { background: var(--surface-raised); }
  .drop-icon {
    display: grid;
    place-items: center;
    width: 48px;
    height: 48px;
    flex: none;
    border-radius: 12px;
    background: var(--primary-soft);
    color: var(--primary);
  }
  .drop.dragging {
    border-color: var(--primary);
    background: var(--primary-soft);
    box-shadow: 0 0 0 3px color-mix(in srgb, var(--primary) 25%, transparent);
  }
  .drop.dragging .drop-icon { background: var(--primary); color: var(--on-primary); }
  .drop-text { flex: 1; min-width: 220px; }
  .drop-actions { display: flex; gap: 0.5rem; flex-wrap: wrap; }
  .drop-title { color: var(--text); font-weight: 600; font-size: 15px; }
  .gap { margin-top: 1rem; }
  .upload { display: flex; flex-direction: column; gap: 0.5rem; padding: 0.85rem 1rem; border-bottom: 1px solid var(--line); }
  .upload:last-child { border-bottom: 0; }
  .grow { flex: 1; min-width: 0; }
  .jobs { display: flex; flex-direction: column; gap: 1rem; margin-top: 1.5rem; }
</style>
