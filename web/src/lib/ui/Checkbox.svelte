<script>
  let { label, checked = $bindable(false), disabled = false, ...rest } = $props()
</script>

<label class="check" class:disabled>
  <input type="checkbox" bind:checked {disabled} {...rest} />
  {label}
</label>

<style>
  .check { display: inline-flex; gap: 0.45rem; align-items: center; margin: 0; font-size: var(--control-font-sm); color: var(--softer); cursor: pointer; }
  .check.disabled { opacity: 0.6; cursor: not-allowed; }
  input { width: 16px; height: 16px; accent-color: var(--primary); margin: 0; }
</style>
