<script>
  let { class: className = '', children, ...rest } = $props()
</script>

<div class="card {className}" {...rest}>{@render children()}</div>

<style>
  .card {
    background: var(--surface-raised);
    border-radius: var(--r-md);
    box-shadow: var(--elevation);
    padding: 1.5rem;
  }
</style>
