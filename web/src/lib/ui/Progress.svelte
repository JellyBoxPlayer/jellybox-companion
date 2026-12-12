<script>
  let { value = null } = $props()
</script>

<div class="progress" role="progressbar" aria-valuemin="0" aria-valuemax="100" aria-valuenow={value === null ? undefined : Math.round(value * 100)}>
  {#if value === null}<div class="bar moving"></div>{:else}<div class="bar" style="width:{Math.round(value * 100)}%"></div>{/if}
</div>

<style>
  .progress { height: 4px; background: rgba(var(--ink), 0.1); border-radius: 999px; overflow: hidden; }
  .bar { height: 100%; background: var(--teal); transition: width 0.2s; }
  .moving { width: 30%; animation: slide 1.2s ease-in-out infinite; }
  @keyframes slide { from { transform: translateX(-100%); } to { transform: translateX(400%); } }
</style>
