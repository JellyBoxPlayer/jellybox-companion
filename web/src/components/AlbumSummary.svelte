<script>
  import { formatDuration } from '../lib/api.js'
  import { byline, shownOf, totalDuration } from '../lib/album.js'
  import { Badge } from '../lib/ui'

  let { album } = $props()

  const kinds = { cue_image: 'Disc image + cue', embedded_cue: 'Image with built-in cue', tracks: 'Separate tracks' }

  const p = $derived(shownOf(album))
  const lossless = $derived(album.sources.every((s) => s.info.lossless))
  const format = $derived.by(() => {
    const info = album.sources[0]?.info
    if (!info) return ''
    const codec = info.codec?.startsWith('pcm_') ? 'WAV' : (info.codec || '').toUpperCase()
    const rate = info.sample_rate ? `${+(info.sample_rate / 1000).toFixed(1)} kHz` : ''
    const depth = info.bit_depth ? `${info.bit_depth}-bit` : ''
    return [codec, [depth, rate].filter(Boolean).join(' / ')].filter(Boolean).join(' · ')
  })
</script>

<div class="info">
  <div class="title">{p.title || 'Unknown album'}</div>
  <div class="muted">{byline(p)}</div>
  <div class="chips">
    <Badge kind="accent">{kinds[album.kind] || album.kind}</Badge>
    <Badge>{format}</Badge>
    {#if lossless}<Badge kind="ok">Lossless</Badge>{/if}
    <span class="muted small">{p.tracks.length} tracks · {formatDuration(totalDuration(p))}{p.discs > 1 ? ` · ${p.discs} discs` : ''}</span>
  </div>
</div>

<style>
  .info { flex: 1; min-width: 0; }
  .title { font-weight: 600; font-size: 1rem; overflow-wrap: anywhere; }
  .chips { display: flex; gap: 0.4rem; align-items: center; flex-wrap: wrap; margin-top: 0.45rem; }
</style>
