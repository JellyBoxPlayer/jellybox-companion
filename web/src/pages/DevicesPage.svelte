<script>
  import { api } from '../lib/api.js'
  import { route, dropQuery } from '../lib/route.svelte.js'
  import { Task } from '../lib/task.svelte.js'
  import { Button, FormRow, IconButton, Notice, PageHeader, Panel, TextField } from '../lib/ui'

  let devices = $state([])
  let code = $state('')
  let pending = $state(null)
  const task = new Task()
  const listTask = new Task()

  const load = () => listTask.run(async () => {
    devices = await api('GET', '/devices')
  })

  const lookup = () => task.run(async () => {
    const r = await api('GET', '/devices/lookup?code=' + encodeURIComponent(code))
    pending = { code, name: r.name }
  })

  function check(e) {
    e.preventDefault()
    lookup()
  }

  const approve = () => task.run(async () => {
    await api('POST', '/devices', { code: pending.code })
    pending = null
    code = ''
    await load()
  })

  const cancel = () => {
    pending = null
    task.error = ''
  }

  const remove = (d) => listTask.run(async () => {
    await api('DELETE', '/devices/' + d.id)
    await load()
  })

  const when = (t) => new Date(t).toLocaleDateString(undefined, { year: 'numeric', month: 'short', day: 'numeric' })

  load()

  const linked = route.query.get('code')
  if (linked) {
    code = linked
    dropQuery()
    lookup()
  }
</script>

<PageHeader title="Devices" description="JellyBox apps that can send music here." />

<Panel flush>
  <FormRow label="Add a device" description="In JellyBox, open Settings > Companion and enter the code it shows.">
    {#if pending}
      <div class="stack">
        <p>Let <strong>{pending.name}</strong> send music to this companion?</p>
        <div class="row">
          <Button onclick={approve} disabled={task.busy}>{task.busy ? 'Adding…' : 'Allow'}</Button>
          <Button variant="ghost" onclick={cancel} disabled={task.busy}>Cancel</Button>
        </div>
      </div>
    {:else}
      <form class="row" onsubmit={check}>
        <TextField label="Code" placeholder="ABC 123" bind:value={code} autocomplete="off" />
        <Button type="submit" disabled={task.busy || !code.trim()} hint={code.trim() ? '' : 'Type the code from JellyBox first.'}>Next</Button>
      </form>
    {/if}
    {#if task.error}<Notice kind="error">{task.error}</Notice>{/if}
  </FormRow>

  <FormRow label="Paired">
    {#if devices.length}
      <ul class="devices">
        {#each devices as d (d.id)}
          <li>
            <div>
              <strong>{d.name}</strong>
              <span class="muted">Added {when(d.created_at)} · last used {when(d.last_seen)}</span>
            </div>
            <IconButton icon="trash" label="Remove" danger onclick={() => remove(d)} />
          </li>
        {/each}
      </ul>
    {:else if !listTask.busy}
      <p class="muted">None yet.</p>
    {/if}
    {#if listTask.error}<Notice kind="error">{listTask.error}</Notice>{/if}
  </FormRow>
</Panel>

<style>
  form { max-width: 460px; align-items: flex-end; }
  .devices { list-style: none; margin: 0; padding: 0; display: grid; gap: 0.5rem; }
  .devices li { display: flex; align-items: center; justify-content: space-between; gap: 1rem; }
  .devices li div { display: grid; gap: 0.15rem; }
  .devices .muted { font-size: 0.85em; }
</style>
