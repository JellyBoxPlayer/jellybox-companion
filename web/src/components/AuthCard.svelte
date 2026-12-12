<script>
  import { Card } from '../lib/ui'

  let { title, description, children } = $props()
</script>

<div class="auth">
  <div class="brand"><img src="/logo.svg" alt="" width="28" height="28" /><span>JellyBox <span class="muted">Companion</span></span></div>
  <Card class="stack narrow">
    <div>
      <h1>{title}</h1>
      <p class="muted">{description}</p>
    </div>
    {@render children()}
  </Card>
</div>

<style>
  .auth { display: flex; flex-direction: column; align-items: center; gap: 1.25rem; width: 100%; }
  .brand { display: flex; align-items: center; gap: 0.6rem; font-weight: 600; font-size: 16px; }
  .brand img { border-radius: 6px; }
</style>
