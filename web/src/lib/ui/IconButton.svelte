<script>
  import Icon from './Icon.svelte'

  let { icon, label, onclick, size = 18, tipAlign = 'end', tipSide = 'bottom', danger = false } = $props()
  let show = $state(false)
</script>

<span class="wrap" role="presentation" onmouseenter={() => (show = true)} onmouseleave={() => (show = false)}>
  <button type="button" class="icon-btn" class:danger aria-label={label} {onclick}
    onfocus={() => (show = true)} onblur={() => (show = false)}>
    <Icon name={icon} {size} />
  </button>
  <span class="tip" class:show class:start={tipAlign === 'start'} class:above={tipSide === 'top'} role="tooltip">{label}</span>
</span>

<style>
  .wrap { position: relative; display: inline-flex; }
  .icon-btn { display: grid; place-items: center; width: 30px; height: 30px; border: 0; border-radius: var(--r-sm); background: none; color: var(--muted); cursor: pointer; }
  .icon-btn:hover { background: rgba(var(--ink), 0.06); color: var(--text); }
  .icon-btn.danger:hover { color: var(--error); }
  .tip {
    position: absolute;
    top: calc(100% + 6px);
    right: 0;
    z-index: 20;
    width: max-content;
    padding: 0.35rem 0.6rem;
    border-radius: var(--r-sm);
    background: var(--surface-raised);
    border: 1px solid rgba(var(--ink), 0.12);
    box-shadow: 0 8px 24px var(--shadow);
    color: var(--text);
    font-size: 12px;
    white-space: nowrap;
    opacity: 0;
    pointer-events: none;
    transition: opacity 0.12s;
  }
  .tip.start { right: auto; left: 0; }
  .tip.above { top: auto; bottom: calc(100% + 6px); }
  .tip.show { opacity: 1; }
</style>
