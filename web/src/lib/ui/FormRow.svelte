<script>
  let { label, description = '', children } = $props()
</script>

<div class="form-row">
  <div class="label">
    <div class="name">{label}</div>
    {#if description}<div class="desc">{description}</div>{/if}
  </div>
  <div class="value">{@render children()}</div>
</div>

<style>
  .form-row { display: grid; grid-template-columns: 240px 1fr; gap: 1.5rem; padding: 1rem 1.25rem; border-bottom: 1px solid var(--line); }
  .form-row:last-child { border-bottom: 0; }
  .name { font-weight: 600; font-size: 0.9rem; }
  .desc { color: var(--muted); font-size: 0.8rem; margin-top: 0.2rem; line-height: 1.45; }
  .value { min-width: 0; display: flex; flex-direction: column; gap: 0.6rem; }
  @media (max-width: 760px) { .form-row { grid-template-columns: 1fr; gap: 0.6rem; } }
</style>
