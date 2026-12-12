<script>
  import { formatDuration } from '../lib/api.js'
  import { trackNumber } from '../lib/album.js'
  import TrackTitle from './TrackTitle.svelte'

  let { album } = $props()
</script>

<table>
  <tbody>
    {#each album.tracks as t}
      <tr>
        <td class="num muted">{trackNumber(album, t)}</td>
        <td><TrackTitle {album} track={t} /></td>
        <td class="num muted">{formatDuration(t.duration)}</td>
      </tr>
    {/each}
  </tbody>
</table>

<style>
  table { width: 100%; border-collapse: collapse; font-size: 13px; }
  td { padding: 0.35rem 0.5rem; border-top: 1px solid var(--line); vertical-align: top; color: var(--softer); }
  td.num { width: 1%; white-space: nowrap; text-align: right; font-variant-numeric: tabular-nums; }
</style>
