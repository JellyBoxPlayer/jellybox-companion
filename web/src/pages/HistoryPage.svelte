<script>
  import { slide } from 'svelte/transition'
  import { formatDuration } from '../lib/api.js'
  import { byline, shownOf, totalDuration, trackNumber } from '../lib/album.js'
  import { store, removeJob, isFinished } from '../lib/jobs.svelte.js'
  import { Badge, Icon, IconButton, PageHeader } from '../lib/ui'
  import Cover from '../components/Cover.svelte'
  import TrackTitle from '../components/TrackTitle.svelte'

  const CARD = 168
  const GAP = 20

  let width = $state(0)
  let openKey = $state(null)

  const items = $derived(
    store.jobs
      .filter(isFinished)
      .flatMap((job) => job.albums.map((album, index) => ({ key: `${job.id}:${index}`, job, album, index, shown: shownOf(album) })))
  )
  const columns = $derived(Math.max(1, Math.floor((width + GAP) / (CARD + GAP))))
  const openIndex = $derived(items.findIndex((i) => i.key === openKey))
  const detailAfter = $derived(openIndex < 0 ? -1 : Math.min(items.length - 1, Math.floor(openIndex / columns) * columns + columns - 1))
  const open = $derived(openIndex >= 0 ? items[openIndex] : null)

  const date = (s) => new Date(s).toLocaleDateString(undefined, { year: 'numeric', month: 'short', day: 'numeric' })

  function toggle(key) {
    openKey = openKey === key ? null : key
  }

  async function remove(item) {
    openKey = null
    await removeJob(item.job)
  }
</script>

<svelte:window onclick={(e) => { if (openKey && !e.target.closest('.card, .detail')) openKey = null }} />

<PageHeader title="History" />

{#if !items.length}
  <div class="empty">
    <Icon name="history" size={28} />
    <p>Nothing imported yet.</p>
  </div>
{:else}
  <div class="grid" bind:clientWidth={width} style="--gap:{GAP}px; --cols:{columns}">
    {#each items as item, i (item.key)}
      <button class="card" class:active={item.key === openKey} onclick={() => toggle(item.key)} aria-expanded={item.key === openKey}>
        <div class="art">
          <Cover jobId={item.job.id} index={item.index} rev={item.album.cover_rev || 0} fluid />
          {#if item.album.state === 'skipped'}<span class="tag"><Badge>Skipped</Badge></span>
          {:else if item.job.lidarr}<span class="tag"><Badge><span class="from"><Icon name="lidarr" size={12} />Lidarr</span></Badge></span>{/if}
        </div>
        <span class="title">{item.shown.title || 'Unknown album'}</span>
        <span class="artist">{item.shown.artist || 'Unknown artist'}</span>
      </button>

      {#if i === detailAfter && open}
        <section class="detail" transition:slide={{ duration: 180 }}>
          <div class="detail-inner">
            <span class="collapse"><IconButton icon="collapse" label="Collapse" onclick={() => (openKey = null)} /></span>
            <Cover jobId={open.job.id} index={open.index} rev={open.album.cover_rev || 0} size={200} />
            <div class="info">
              <div class="title-row">
                <h2>{open.shown.title || 'Unknown album'}</h2>
                <IconButton icon="trash" label="Remove from history" danger tipAlign="start" onclick={() => remove(open)} />
              </div>
              <div class="muted">{byline(open.shown)}</div>
              <dl>
                {#if open.album.state === 'skipped'}
                  <dt>Status</dt><dd>Skipped</dd>
                {:else if open.job.lidarr}
                  <dt>Status</dt><dd><Badge kind="ok">Converted for Lidarr</Badge></dd>
                {:else}
                  <dt>Folder</dt><dd><code>{open.album.placed}</code>{#if open.album.replaced}<span class="muted">{' · '}replaced the old copy</span>{/if}</dd>
                  {#if open.album.rescan}<dt>Media server</dt><dd>{open.album.rescan}</dd>{/if}
                {/if}
                <dt>Added</dt><dd>{date(open.job.updated_at)}</dd>
                <dt>Tracks</dt><dd>{open.shown.tracks.length} · {formatDuration(totalDuration(open.shown))}</dd>
                {#if open.album.match?.release}
                  <dt>MusicBrainz</dt>
                  <dd><a href="https://musicbrainz.org/release/{open.album.match.release.id}" target="_blank" rel="noreferrer">{[open.album.match.release.date, open.album.match.release.country, open.album.match.release.label].filter(Boolean).join(' · ') || 'View release'}</a></dd>
                {/if}
              </dl>
              <ol class="tracks">
                {#each open.shown.tracks as t}
                  <li>
                    <span class="num">{trackNumber(open.shown, t)}</span>
                    <span class="name"><TrackTitle album={open.shown} track={t} /></span>
                    <span class="num">{formatDuration(t.duration)}</span>
                  </li>
                {/each}
              </ol>
            </div>
          </div>
        </section>
      {/if}
    {/each}
  </div>
{/if}

<style>
  .grid { display: grid; grid-template-columns: repeat(var(--cols), minmax(0, 1fr)); gap: var(--gap); }
  .card {
    display: flex;
    flex-direction: column;
    gap: 0.15rem;
    padding: 0;
    border: 0;
    background: none;
    color: var(--text);
    font: inherit;
    text-align: left;
    cursor: pointer;
    min-width: 0;
  }
  .art { position: relative; margin-bottom: 0.45rem; transition: transform 0.18s ease; }
  .art :global(.cover) { border-radius: 6px; box-shadow: var(--elevation); }
  .card:hover .art { transform: scale(1.02); }
  .card.active .art { transform: scale(1.06); z-index: 1; }
  .tag { position: absolute; left: 6px; bottom: 6px; }
  .title { font-weight: 600; font-size: 14px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .artist { color: var(--muted); font-size: 13px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }

  .detail { grid-column: 1 / -1; }
  .detail-inner {
    position: relative;
    display: flex;
    gap: 1.5rem;
    padding: 1.25rem;
    background: var(--surface-raised);
    border-radius: var(--r-md);
    box-shadow: var(--elevation);
  }
  .info { flex: 1; min-width: 0; }
  .collapse { position: absolute; top: 0.75rem; right: 0.75rem; }
  .title-row { display: flex; align-items: center; gap: 0.35rem; padding-right: 2.5rem; }
  h2 { margin: 0; font-size: 1.2rem; }
  dl { display: grid; grid-template-columns: 110px 1fr; gap: 0.3rem 1rem; margin: 1rem 0; font-size: 13px; }
  dt { color: var(--dim); }
  dd { margin: 0; min-width: 0; overflow-wrap: anywhere; }
  dd a { color: var(--softer); }
  .tracks { list-style: none; margin: 0; padding: 0; font-size: 13px; columns: 2; column-gap: 2rem; }
  .tracks li { display: flex; gap: 0.6rem; padding: 0.3rem 0; border-top: 1px solid var(--line); break-inside: avoid; }
  .num { color: var(--dim); font-variant-numeric: tabular-nums; flex: none; }
  .tracks .num:first-child { min-width: 1.6rem; text-align: right; }
  .name { flex: 1; min-width: 0; color: var(--softer); }
  .empty { display: flex; flex-direction: column; align-items: center; gap: 0.4rem; padding: 3rem 1rem; color: var(--dim); }
  .empty p { margin: 0; color: var(--muted); }
  @media (max-width: 860px) { .tracks { columns: 1; } }
  @media (max-width: 560px) { .detail-inner { flex-direction: column; } }
  .from { display: inline-flex; align-items: center; gap: 0.3rem; }
</style>
