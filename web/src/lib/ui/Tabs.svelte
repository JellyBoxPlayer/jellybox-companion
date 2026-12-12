<script>
  let { tabs, value = $bindable() } = $props()
</script>

<div class="tabs" role="tablist">
  {#each tabs as t}
    <button type="button" role="tab" aria-selected={value === t.id} class:on={value === t.id} onclick={() => (value = t.id)}>{t.label}</button>
  {/each}
</div>

<style>
  .tabs { display: flex; gap: 0.25rem; border-bottom: 1px solid var(--line); }
  button {
    height: 38px;
    padding: 0 0.9rem;
    margin-bottom: -1px;
    border: 0;
    border-bottom: 2px solid transparent;
    background: none;
    color: var(--muted);
    font: inherit;
    font-weight: 500;
    cursor: pointer;
  }
  button:hover { color: var(--text); }
  button.on { color: var(--text); border-bottom-color: var(--primary); }
</style>
