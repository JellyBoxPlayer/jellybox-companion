<script>
  let { reason = '', align = 'start', children } = $props()
  let open = $state(false)
  const id = `hint-${Math.random().toString(36).slice(2, 9)}`
</script>

{#if reason}
  <span
    class="why"
    role="button"
    tabindex="0"
    aria-describedby={id}
    onmouseenter={() => (open = true)}
    onmouseleave={() => (open = false)}
    onfocus={() => (open = true)}
    onblur={() => (open = false)}
    onclick={() => (open = !open)}
    onkeydown={(e) => e.key === 'Escape' && (open = false)}
  >
    {@render children()}
    <span {id} role="tooltip" class="pop" class:open class:end={align === 'end'}>{reason}</span>
  </span>
{:else}
  {@render children()}
{/if}

<style>
  .why { position: relative; display: inline-flex; outline: none; border-radius: var(--r-sm); }
  .why:focus-visible { box-shadow: 0 0 0 2px var(--primary); }
  .why :global(button:disabled) { pointer-events: none; }
  .pop {
    position: absolute;
    bottom: calc(100% + 8px);
    left: 0;
    z-index: 20;
    width: max-content;
    max-width: min(280px, 80vw);
    padding: 0.55rem 0.75rem;
    border-radius: var(--r-sm);
    background: var(--surface-raised);
    border: 1px solid rgba(var(--ink), 0.12);
    box-shadow: 0 8px 24px var(--shadow);
    color: var(--text);
    font: 400 0.85rem/1.4 var(--sans);
    text-align: left;
    white-space: normal;
    opacity: 0;
    transform: translateY(4px);
    pointer-events: none;
    transition: opacity 0.12s, transform 0.12s;
  }
  .pop.end { left: auto; right: 0; }
  .pop.open { opacity: 1; transform: none; }
</style>
