<script>
  import { api } from '../lib/api.js'
  import { Button, Icon, Notice } from '../lib/ui'

  let { onPick } = $props()
  let view = $state(null)
  let error = $state('')

  async function open(path) {
    error = ''
    try {
      view = await api('GET', '/setup/browse?path=' + encodeURIComponent(path || ''))
    } catch (e) {
      error = e.message
    }
  }

  function join(base, name) {
    if (!base) return name
    const sep = base.includes('\\') ? '\\' : '/'
    return base.endsWith(sep) ? base + name : base + sep + name
  }

  open('')
</script>

<div class="browser">
  <div class="row path">
    {#if view?.parent}
      <Button variant="secondary" size="sm" onclick={() => open(view.parent)}>Up</Button>
    {/if}
    <code>{view?.path || 'Computer'}</code>
    <div style="flex:1"></div>
    {#if view?.path}
      <Button size="sm" onclick={() => onPick(view.path)}>Use this folder</Button>
    {/if}
  </div>
  {#if error}<Notice kind="error">{error}</Notice>{/if}
  <ul>
    {#each view?.dirs ?? [] as d}
      <li><Button variant="ghost" block class="dir" onclick={() => open(join(view.path, d))}>
        <Icon name="folder" />
        {d}
      </Button></li>
    {:else}
      {#if view}<li class="muted small">No folders here.</li>{/if}
    {/each}
  </ul>
</div>

<style>
  .browser { border: 1px solid var(--line); border-radius: var(--r-sm); overflow: hidden; background: rgba(var(--ink), 0.02); }
  .path { padding: 0.6rem; background: rgba(var(--ink), 0.04); border-bottom: 1px solid var(--line); }
  ul { list-style: none; margin: 0; padding: 0.25rem; max-height: 280px; overflow: auto; }
  li :global(.dir) { color: var(--softer); font-weight: 500; }
  li :global(.dir svg) { color: var(--primary); flex: none; }
  li.muted { padding: 0.5rem; }
</style>
