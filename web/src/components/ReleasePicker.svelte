<script>
  import { Button, TextField } from '../lib/ui'

  let { busy, onPick } = $props()
  let link = $state('')
</script>

<form class="row" onsubmit={(e) => { e.preventDefault(); onPick(link) }}>
  <TextField class="grow" size="sm" placeholder="https://musicbrainz.org/release/…" aria-label="MusicBrainz release link" bind:value={link} />
  <Button type="submit" size="sm" variant="secondary" disabled={busy || !link.trim()}
    hint={link.trim() ? '' : 'Paste a link to the release page on musicbrainz.org first.'}>
    {busy ? 'Looking up…' : 'Use this release'}
  </Button>
</form>

<style>
  form :global(.grow) { flex: 1; min-width: 220px; }
</style>
