<script>
  let { album, track } = $props()
</script>

{track.title || '—'}{#if track.artist && track.artist !== album.artist}<span class="muted">{' · '}{track.artist}</span>{/if}
