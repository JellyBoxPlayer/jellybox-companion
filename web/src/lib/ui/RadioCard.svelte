<script>
  let { title, selected = false, onclick, children } = $props()
</script>

<button type="button" role="radio" aria-checked={selected} class="option" class:on={selected} {onclick}>
  <strong>{title}</strong>
  {#if children}{@render children()}{/if}
</button>

<style>
  .option {
    display: flex;
    flex-direction: column;
    align-items: flex-start;
    gap: 0.35rem;
    min-width: 0;
    padding: 0.75rem 0.9rem;
    text-align: left;
    font: inherit;
    color: var(--text);
    background: rgba(var(--ink), 0.035);
    border: 1px solid rgba(var(--ink), 0.08);
    border-radius: var(--r-sm);
    cursor: pointer;
    transition: background 0.18s ease, border-color 0.18s ease;
  }
  .option:hover { background: rgba(var(--ink), 0.07); }
  .option.on { border-color: var(--primary); box-shadow: inset 0 0 0 1px var(--primary); background: var(--primary-soft); }
  strong { font-weight: 600; font-size: 0.9rem; }
  .option :global(code) { font-size: 0.78rem; overflow-wrap: anywhere; color: var(--muted); background: none; padding: 0; }
</style>
