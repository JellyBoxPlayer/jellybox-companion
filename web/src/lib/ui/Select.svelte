<script>
  let {
    label = '',
    value = $bindable(),
    options = [],
    id = 's-' + Math.random().toString(36).slice(2, 9),
    inline = false,
    size = 'md',
    ...rest
  } = $props()

  const items = $derived(options.map((o) => (Array.isArray(o) ? { value: o[0], label: o[1] } : typeof o === 'object' ? o : { value: o, label: o })))
</script>

<div class="field" class:inline>
  {#if label}<label for={id}>{label}</label>{/if}
  <select {id} class="ui-control {size}" bind:value {...rest}>
    {#each items as o}<option value={o.value}>{o.label}</option>{/each}
  </select>
</div>

<style>
  .field { min-width: 0; }
  .inline { display: inline-flex; align-items: center; gap: 0.6rem; }
  .inline label { margin: 0; }
  select { width: 100%; cursor: pointer; }
  .inline select { width: auto; }
</style>
