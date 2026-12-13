<script>
  import { Button, Notice } from '../lib/ui'

  let { update, current, install } = $props()

  const key = 'jbx-hidden-update'
  let hidden = $state(read())

  function read() {
    try {
      return localStorage.getItem(key) || ''
    } catch {
      return ''
    }
  }

  function hide() {
    hidden = update.version
    try {
      localStorage.setItem(key, update.version)
    } catch {}
  }
</script>

{#if hidden !== update.version}
  <Notice kind="info" class="update">
    <div class="row">
      <div class="text">
        <p><strong>Version {update.version} is out.</strong> You have {current.replace(/^v/, '')}.</p>
        {#if install === 'docker'}
          <p>To update, run <code>docker compose pull && docker compose up -d</code> in the folder with your compose file.</p>
        {:else}
          <p>Download it from the release page, replace the old file and start it again.</p>
        {/if}
      </div>
      <div class="actions">
        <a class="link" href={update.url} target="_blank" rel="noreferrer">What's new</a>
        <Button variant="ghost" size="sm" onclick={hide}>Hide</Button>
      </div>
    </div>
  </Notice>
{/if}

<style>
  :global(.notice.update) { margin-bottom: 1.25rem; }
  .row { display: flex; align-items: center; justify-content: space-between; gap: 1rem; flex-wrap: wrap; }
  .text p { margin: 0 0 0.25rem; }
  .actions { display: flex; align-items: center; gap: 0.75rem; }
  .link { font-weight: 600; }
</style>
