<script>
  let { jobId, index, rev = 0, size = 96, fluid = false } = $props()
  let failed = $state(false)
  const src = $derived(`/api/v1/jobs/${jobId}/albums/${index}/cover?v=${rev}`)
  $effect(() => {
    src
    failed = false
  })
</script>

<div class="cover" class:fluid style={fluid ? '' : `width:${size}px;height:${size}px`}>
  {#if !failed}
    <img {src} alt="" loading="lazy" onerror={() => (failed = true)} />
  {:else}
    <svg viewBox="0 0 256 256" width={size * 0.4} height={size * 0.4} aria-hidden="true"><path fill="currentColor" d="M128 24a104 104 0 1 0 104 104A104.11 104.11 0 0 0 128 24Zm0 192a88 88 0 1 1 88-88 88.1 88.1 0 0 1-88 88Zm0-128a40 40 0 1 0 40 40 40 40 0 0 0-40-40Zm0 64a24 24 0 1 1 24-24 24 24 0 0 1-24 24Z"/></svg>
  {/if}
</div>

<style>
  .cover {
    flex: none;
    display: grid;
    place-items: center;
    border-radius: 4px;
    overflow: hidden;
    background: var(--chip);
    color: var(--dim);
  }
  .fluid { width: 100%; aspect-ratio: 1; }
  img { width: 100%; height: 100%; object-fit: cover; display: block; }
</style>
