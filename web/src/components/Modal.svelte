<script>
  let { open = false, title = '', onclose = () => {}, children } = $props()
</script>

{#if open}
  <div
    class="modal-overlay"
    role="presentation"
    onclick={(e) => e.target === e.currentTarget && onclose()}
  >
    <div class="modal-card card" role="dialog" aria-modal="true">
      {#if title}<h2>{title}</h2>{/if}
      {@render children?.()}
    </div>
  </div>
{/if}
