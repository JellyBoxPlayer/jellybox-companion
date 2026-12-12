<script>
  let { options, value = $bindable(), label = '', onchange } = $props()
</script>

<div class="segmented" role="radiogroup" aria-label={label}>
  {#each options as o}
    <button type="button" role="radio" aria-checked={value === o.value} class:on={value === o.value}
      onclick={() => { value = o.value; onchange?.(o.value) }}>{o.label}</button>
  {/each}
</div>

<style>
  .segmented { display: inline-flex; flex-wrap: wrap; gap: 2px; padding: 2px; border-radius: var(--r-sm); background: rgba(var(--ink), 0.05); border: 1px solid var(--line); }
  button {
    height: calc(var(--control-h) - 6px);
    padding: 0 0.85rem;
    border: 0;
    border-radius: 4px;
    background: none;
    color: var(--soft);
    font: inherit;
    font-size: var(--control-font-sm);
    font-weight: 500;
    cursor: pointer;
  }
  button:hover { color: var(--text); background: rgba(var(--ink), 0.05); }
  button.on { background: var(--primary); color: var(--on-primary); }
</style>
