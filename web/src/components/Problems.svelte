<script>
  import { Notice } from '../lib/ui'

  let { problems = [] } = $props()

  const parts = (text) => text.split(/(`[^`]+`)/g).map((p) => (p.startsWith('`') ? { code: p.slice(1, -1) } : { text: p }))
</script>

{#snippet rich(text)}{#each parts(text) as part}{#if part.code}<code>{part.code}</code>{:else}{part.text}{/if}{/each}{/snippet}

{#each problems as p (p.code)}
  <Notice kind={p.level}>
    <p>{@render rich(p.message)}</p>
    {#if p.fix}<p class="fix">{@render rich(p.fix)}</p>{/if}
  </Notice>
{/each}
