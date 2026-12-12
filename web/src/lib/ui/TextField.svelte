<script>
  let {
    label = '',
    value = $bindable(''),
    ref = $bindable(null),
    type = 'text',
    id = 'f-' + Math.random().toString(36).slice(2, 9),
    error = '',
    size = 'md',
    class: className = '',
    ...rest
  } = $props()
</script>

<div class="field {className}">
  {#if label}<label for={id}>{label}</label>{/if}
  <input bind:this={ref} {id} {type} class="ui-control {size}" bind:value aria-invalid={!!error} {...rest} />
  {#if error}<p class="error">{error}</p>{/if}
</div>

<style>
  .field { min-width: 0; }
  .error { margin: 0.35rem 0 0; font-size: 0.85rem; color: var(--error); }
</style>
