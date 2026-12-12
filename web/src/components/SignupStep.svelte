<script>
  import { api } from '../lib/api.js'
  import { Task } from '../lib/task.svelte.js'
  import { Button, Notice, TextField } from '../lib/ui'
  import AuthCard from './AuthCard.svelte'

  let { onDone } = $props()
  let username = $state('')
  let password = $state('')
  let repeat = $state('')
  const task = new Task()

  const mismatch = $derived(repeat.length > 0 && repeat !== password)
  const short = $derived(password.length > 0 && password.length < 8)
  const blocked = $derived(
    !username.trim() ? 'Choose a username first.'
    : password.length < 8 ? 'The password needs at least 8 characters.'
    : repeat !== password ? 'Type the same password in both fields.'
    : ''
  )

  function create(e) {
    e.preventDefault()
    if (blocked) return
    task.run(async () => {
      await api('POST', '/signup', { username, password })
      await onDone()
    })
  }
</script>

<AuthCard title="Create your account" description="This is the first time JellyBox Companion runs here. Create the account you'll use to set it up and import music.">
  <form class="stack" onsubmit={create}>
    <TextField label="Username" bind:value={username} autocomplete="username" maxlength="64" required />
    <TextField label="Password" type="password" bind:value={password} autocomplete="new-password" required
      error={short ? 'At least 8 characters.' : ''} />
    <TextField label="Repeat password" type="password" bind:value={repeat} autocomplete="new-password" required
      error={mismatch ? "The passwords don't match." : ''} />
    {#if task.error}<Notice kind="error">{task.error}</Notice>{/if}
    <div>
      <Button type="submit" disabled={task.busy || !!blocked} hint={blocked}>{task.busy ? 'Creating…' : 'Create account'}</Button>
    </div>
  </form>
</AuthCard>
