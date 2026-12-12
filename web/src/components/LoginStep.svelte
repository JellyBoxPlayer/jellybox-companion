<script>
  import { api } from '../lib/api.js'
  import { Task } from '../lib/task.svelte.js'
  import { Button, Notice, TextField } from '../lib/ui'
  import AuthCard from './AuthCard.svelte'

  let { info, onDone } = $props()
  let forgot = $state(false)
  let username = $state('')
  let password = $state('')
  const task = new Task()
  const command = $derived(info.install === 'docker' ? 'docker exec jellybox-companion jellybox-companion reset-password' : 'jellybox-companion reset-password')

  function signIn(e) {
    e.preventDefault()
    task.run(async () => {
      await api('POST', '/session', { username, password })
      await onDone()
    })
  }
</script>

<AuthCard title="Sign in" description="Use the JellyBox Companion account created when it was set up.">
  <form class="stack" onsubmit={signIn}>
    <TextField label="Username" bind:value={username} autocomplete="username" required />
    <TextField label="Password" type="password" bind:value={password} autocomplete="current-password" required />
    {#if task.error}<Notice kind="error">{task.error}</Notice>{/if}
    <div class="row">
      <Button type="submit" disabled={task.busy || !username || !password}
        hint={task.busy ? '' : !username ? 'Enter your username first.' : 'Enter your password first.'}>
        {task.busy ? 'Signing in…' : 'Sign in'}
      </Button>
      <Button variant="ghost" onclick={() => (forgot = !forgot)}>Forgot your password?</Button>
    </div>
  </form>
  {#if forgot}
    <Notice class="small">
      <p>On the machine where the companion runs, open a terminal and run:</p>
      <p><code>{command}</code></p>
      <p>It lists the accounts. Run it again with a username at the end to get a new password for that account.</p>
      {#if info.install === 'docker'}<p class="muted">If your container has another name, use that name instead of the first <code>jellybox-companion</code>.</p>{/if}
    </Notice>
  {/if}
</AuthCard>
