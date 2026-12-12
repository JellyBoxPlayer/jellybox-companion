<script>
  let { kind = 'ok' } = $props()
</script>

<span class="dot {kind}" aria-hidden="true"></span>

<style>
  .dot { width: 8px; height: 8px; border-radius: 50%; display: inline-block; flex: none; }
  .ok { background: var(--ok); }
  .error { background: var(--error); }
  .off { background: var(--dim); }
  .busy { background: var(--teal); animation: pulse 1s ease-in-out infinite alternate; }
  @keyframes pulse { from { opacity: 0.3; } to { opacity: 1; } }
</style>
