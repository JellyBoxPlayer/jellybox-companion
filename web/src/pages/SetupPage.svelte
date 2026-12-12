<script>
  import MusicFolderForm from '../components/MusicFolderForm.svelte'
  import { PageHeader, Panel } from '../lib/ui'

  let { info, onDone } = $props()
</script>

<main class="setup">
  <div class="brand">
    <img src="/logo.svg" alt="" width="24" height="24" />
    <span>JellyBox <span class="muted">Companion</span></span>
  </div>
  <PageHeader title="Pick your music folder" description="The companion prepares albums in its own work folder and only copies finished albums into your music folder. Use the same folder your media server reads." />
  <Panel title="Music folder">
    <MusicFolderForm {info} firstRun onSaved={onDone} />
  </Panel>
</main>

<style>
  .setup { max-width: 760px; margin: 0 auto; padding: 2.5rem 1rem 4rem; }
  .brand { display: flex; align-items: center; gap: 0.6rem; font-weight: 600; margin-bottom: 2rem; }
  .brand img { border-radius: 6px; }
</style>
