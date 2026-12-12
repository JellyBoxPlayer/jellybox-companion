<script>
  import MusicFolderForm from '../components/MusicFolderForm.svelte'
  import { PageHeader, Panel } from '../lib/ui'

  let { info, onChange } = $props()
  let saved = $state('')
</script>

<PageHeader title="Music folder" description="Use the same folder your media server reads." />
<Panel title="Folder">
  <MusicFolderForm {info} onSaved={async () => { saved = 'Saved.'; await onChange() }} />
  {#if saved}<p class="muted small" style="margin:0.75rem 0 0">{saved}</p>{/if}
</Panel>
