<script>
  import Icon from './Icon.svelte'

  let { title, description = '', icon = '' } = $props()
</script>

<header class="page-header">
  <div class="text">
    <h1>{#if icon}<Icon name={icon} size={26} />{/if}{title}</h1>
    {#if description}<p>{description}</p>{/if}
  </div>
</header>

<style>
  .page-header { display: flex; align-items: flex-end; gap: 1rem; flex-wrap: wrap; margin-bottom: 1.25rem; }
  .text { flex: 1; min-width: 240px; }
  h1 { font-size: 1.4rem; margin: 0; display: flex; align-items: center; gap: 0.5rem; }
  p { margin: 0.3rem 0 0; color: var(--muted); font-size: 0.9rem; max-width: 70ch; }
</style>
