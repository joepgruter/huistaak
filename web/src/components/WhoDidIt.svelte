<script>
  import Modal from './Modal.svelte'

  let {
    open = false,
    title = '',
    members = [],
    disabled = false,
    remember = false,
    onpick,
    onclose
  } = $props()

  let rememberChecked = $state(false)
  $effect(() => {
    if (open) rememberChecked = false
  })
</script>

<Modal {open} {title} {onclose}>
  <div class="who-grid">
    {#each members as m (m.id)}
      <button class="btn who-btn" {disabled} onclick={() => onpick?.(m.id, rememberChecked)}>
        <span class="dot" style="background: {m.color || 'var(--accent)'}"></span>
        {m.name}
      </button>
    {/each}
    <button class="btn who-btn" {disabled} onclick={() => onpick?.(null, rememberChecked)}>
      <span class="muted">—</span> Niemand
    </button>
  </div>
  {#if remember}
    <label class="remember-row">
      <input type="checkbox" bind:checked={rememberChecked} />
      <span class="muted">Niet meer vragen deze sessie</span>
    </label>
  {/if}
  <div class="row" style="justify-content: flex-end; margin-top: 10px">
    <button class="btn small" {disabled} onclick={onclose}>Annuleren</button>
  </div>
</Modal>

<style>
  .remember-row {
    display: flex;
    align-items: center;
    gap: 8px;
    margin-top: 12px;
    cursor: pointer;
  }
</style>
