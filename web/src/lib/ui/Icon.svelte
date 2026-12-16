<script>
  import CaretUp from 'phosphor-svelte/lib/CaretUp'
  import ClockCounterClockwise from 'phosphor-svelte/lib/ClockCounterClockwise'
  import Devices from 'phosphor-svelte/lib/Devices'
  import DownloadSimple from 'phosphor-svelte/lib/DownloadSimple'
  import Folder from 'phosphor-svelte/lib/Folder'
  import HardDrives from 'phosphor-svelte/lib/HardDrives'
  import Layout from 'phosphor-svelte/lib/Layout'
  import List from 'phosphor-svelte/lib/List'
  import MusicNotes from 'phosphor-svelte/lib/MusicNotes'
  import SignOut from 'phosphor-svelte/lib/SignOut'
  import Trash from 'phosphor-svelte/lib/Trash'
  import Sun from 'phosphor-svelte/lib/Sun'
  import Moon from 'phosphor-svelte/lib/Moon'
  import Waveform from 'phosphor-svelte/lib/Waveform'

  let { name, size = 18, weight = 'regular' } = $props()

  const icons = {
    import: DownloadSimple, history: ClockCounterClockwise, folder: Folder, layout: Layout, server: HardDrives, convert: Waveform,
    logout: SignOut, menu: List, music: MusicNotes, collapse: CaretUp, trash: Trash, sun: Sun, moon: Moon,
    devices: Devices,
  }
  const images = { lidarr: '/lidarr.svg' }
  const Component = $derived(icons[name])
</script>

{#if images[name]}
  <img src={images[name]} width={size} height={size} alt="" aria-hidden="true" style="flex:none;display:block" />
{:else}
  <Component {size} {weight} aria-hidden="true" style="flex:none;display:block" />
{/if}
