<script>
  let { kind = '', children } = $props()
</script>

<span class="badge {kind}">{@render children()}</span>

<style>
  .badge {
    display: inline-block;
    font-family: var(--sans);
    font-size: 12px;
    font-weight: 500;
    line-height: 1.5;
    padding: 1px 8px;
    border-radius: 4px;
    background: rgba(var(--ink), 0.06);
    color: var(--soft);
    white-space: nowrap;
  }
  .accent { background: var(--primary-soft); color: var(--primary-hover); }
  .ok { color: var(--ok); }
  .warn { background: var(--warn-soft); color: var(--warn); }
  .error { background: var(--error-soft); color: var(--error); }
</style>
