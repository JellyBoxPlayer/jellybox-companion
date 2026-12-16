<script>
  import Icon from './Icon.svelte'

  let { title = '', subtitle = '', icon = '', actions, flush = false, children } = $props()
</script>

<section class="panel">
  {#if title || actions}
    <div class="head">
      <div class="titles">
        {#if icon}<span class="icon"><Icon name={icon} size={18} /></span>{/if}
        {#if title}<h2>{title}</h2>{/if}
        {#if subtitle}<span>{subtitle}</span>{/if}
      </div>
      {#if actions}<div class="actions">{@render actions()}</div>{/if}
    </div>
  {/if}
  <div class="body" class:flush>{@render children()}</div>
</section>

<style>
  .panel { background: var(--surface-raised); border-radius: var(--r-md); box-shadow: var(--elevation); overflow: hidden; }
  .head { display: flex; align-items: center; gap: 0.75rem; padding: 0.7rem 1rem; border-bottom: 1px solid var(--line); background: rgba(var(--ink), 0.02); }
  .titles { flex: 1; min-width: 0; display: flex; align-items: baseline; gap: 0.6rem; flex-wrap: wrap; }
  .titles .icon { align-self: center; }
  h2 { font-size: 0.95rem; font-weight: 600; margin: 0; letter-spacing: 0; }
  .titles span { color: var(--dim); font-size: 0.8rem; }
  .actions { display: flex; gap: 0.25rem; }
  .body { padding: 1rem; }
  .body.flush { padding: 0; }
</style>
