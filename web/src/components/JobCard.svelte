<script>
  import AlbumCard from './AlbumCard.svelte'
  import { Button, Notice, Panel, Progress } from '../lib/ui'

  let { job, libraries = [], onRemove } = $props()
  let showIgnored = $state(false)

  const when = $derived(new Date(job.created_at).toLocaleString(undefined, { dateStyle: 'medium', timeStyle: 'short' }))
  const subtitle = $derived(job.lidarr ? `${when} · From Lidarr: ${job.lidarr.title || job.lidarr.download_id}` : when)
  const title = $derived(
    job.state === 'analysing' ? `Looking at ${job.files.length} file${job.files.length === 1 ? '' : 's'}…`
    : job.state === 'done' ? 'Added to your library'
    : job.state === 'failed' ? "Couldn't use this upload"
    : `${job.albums.length} album${job.albums.length === 1 ? '' : 's'} found`
  )
</script>

<Panel {title} {subtitle} icon={job.lidarr ? 'lidarr' : ''} flush>
  {#snippet actions()}
    <Button variant="ghost" size="sm" onclick={onRemove}>{job.state === 'analysing' ? 'Cancel' : 'Remove'}</Button>
  {/snippet}

  {#if job.state === 'analysing'}
    <div class="pad"><Progress /></div>
  {/if}
  {#if job.error || job.warnings?.length}
    <div class="pad notes">
      {#if job.error}<Notice kind="error">{job.error}</Notice>{/if}
      {#each job.warnings || [] as w}<Notice kind="warning">{w}</Notice>{/each}
    </div>
  {/if}

  {#each job.albums as album, i (i)}
    <AlbumCard {album} jobId={job.id} index={i} {libraries} lidarr={!!job.lidarr} />
  {/each}

  {#if job.ignored?.length}
    <div class="pad ignored">
      <Button variant="ghost" size="sm" onclick={() => (showIgnored = !showIgnored)}>
        {showIgnored ? 'Hide' : 'Show'} {job.ignored.length} file{job.ignored.length === 1 ? '' : 's'} that will be left out
      </Button>
      {#if showIgnored}
        <ul class="muted small">{#each job.ignored as f}<li>{f}</li>{/each}</ul>
      {/if}
    </div>
  {/if}
</Panel>

<style>
  .pad { padding: 0.85rem 1rem; border-bottom: 1px solid var(--line); }
  .notes { display: flex; flex-direction: column; gap: 0.5rem; }
  .ignored { border-bottom: 0; border-top: 1px solid var(--line); margin-top: -1px; }
  ul { margin: 0.5rem 0 0; padding-left: 1.25rem; }
</style>
