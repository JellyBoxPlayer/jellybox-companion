<script>
  import Hint from './Hint.svelte'

  let {
    variant = 'primary',
    size = 'md',
    type = 'button',
    disabled = false,
    hint = '',
    hintAlign = 'start',
    block = false,
    class: className = '',
    children,
    ...rest
  } = $props()
</script>

{#snippet button()}
  <button {type} {disabled} class="btn {variant} {size} {className}" class:block {...rest}>{@render children()}</button>
{/snippet}

{#if disabled && hint}
  <Hint reason={hint} align={hintAlign}>{@render button()}</Hint>
{:else}
  {@render button()}
{/if}

<style>
  .btn {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    gap: 8px;
    height: var(--control-h);
    padding: 0 14px;
    font-family: var(--sans);
    font-weight: 500;
    font-size: var(--control-font);
    line-height: 1;
    white-space: nowrap;
    border-radius: var(--r-sm);
    border: 1px solid transparent;
    cursor: pointer;
    transition: background 0.15s ease, border-color 0.15s ease, color 0.15s ease;
  }
  .btn.sm { height: var(--control-h-sm); padding: 0 10px; gap: 6px; font-size: var(--control-font-sm); }
  .btn.block { width: 100%; justify-content: flex-start; }
  .primary { background: var(--primary); color: var(--on-primary); }
  .primary:hover:not(:disabled) { background: var(--primary-hover); }
  .secondary { background: rgba(var(--ink), 0.05); border-color: var(--line); color: var(--softer); }
  .secondary:hover:not(:disabled) { background: rgba(var(--ink), 0.1); border-color: rgba(var(--ink), 0.2); }
  .ghost { background: transparent; color: var(--muted); }
  .ghost:hover:not(:disabled) { background: rgba(var(--ink), 0.06); color: var(--text); }
  .btn:disabled { opacity: 0.45; cursor: not-allowed; }
</style>
