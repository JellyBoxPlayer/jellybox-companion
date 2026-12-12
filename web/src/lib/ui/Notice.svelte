<script>
  let { kind = 'info', fix = '', class: className = '', children } = $props()
</script>

<div class="notice {kind} {className}" role={kind === 'error' ? 'alert' : undefined}>
  {@render children()}
  {#if fix}<p class="fix">{fix}</p>{/if}
</div>

<style>
  .notice { border-radius: var(--r-sm); padding: 0.8rem 1rem; font-size: 0.925rem; }
  .info { background: rgba(var(--ink), 0.05); color: var(--softer); }
  .error { background: var(--error-soft); color: var(--error); }
  .warning { background: var(--warn-soft); color: var(--warn); }
  .notice :global(p:last-child) { margin: 0; }
  .notice :global(.fix) { color: var(--softer); margin-top: 0.35rem; }
</style>
