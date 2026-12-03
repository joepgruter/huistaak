<script>
  import { api } from '../api.js'

  let { members = [], onrefresh } = $props()

  let name = $state('')
  let color = $state('#4f8cff')
  let error = $state('')

  async function add(e) {
    e.preventDefault()
    error = ''
    try {
      await api.post('/api/v1/members', { name: name.trim(), color })
      name = ''
      onrefresh?.()
    } catch (err) {
      error = err.message
    }
  }

  async function remove(m) {
    if (!confirm(`Huisgenoot "${m.name}" verwijderen? De eerdere afvinkjes worden anoniem.`)) return
    error = ''
    try {
      await api.del(`/api/v1/members/${m.id}`)
      onrefresh?.()
    } catch (err) {
      error = err.message
    }
  }

  async function setColor(m, c) {
    error = ''
    try {
      await api.patch(`/api/v1/members/${m.id}`, { color: c })
      onrefresh?.()
    } catch (err) {
      error = err.message
    }
  }
</script>

{#if error}<div class="error-banner">{error}</div>{/if}

<div class="card">
  <h2>Huisgenoten</h2>
  <form class="inline" onsubmit={add}>
    <input class="grow" placeholder="Naam" bind:value={name} required />
    <input type="color" bind:value={color} title="Kleur" style="width: 42px; padding: 2px; height: 34px" />
    <button class="btn primary" type="submit">Toevoegen</button>
  </form>
  <p class="hint" style="margin: 0 0 12px">
    Kleuren identificeren huisgenoten in de app — de “Ik ben”-kiezer, het
    klassement en het logboek.
  </p>

  {#if members.length === 0}
    <p class="empty">Nog geen huisgenoten — voeg de bewoners van je huis toe.</p>
  {:else}
    <ul class="list">
      {#each members as m (m.id)}
        <li>
          <span class="dot" style="background: {m.color || 'var(--accent)'}"></span>
          <div class="grow">{m.name}</div>
          <label class="muted" style="display: flex; align-items: center; gap: 6px">
            Kleur
            <input
              type="color"
              value={m.color || '#4f8cff'}
              onchange={(e) => setColor(m, e.target.value)}
              title="Kleur wijzigen"
              style="width: 42px; padding: 2px; height: 30px"
            />
          </label>
          <button class="btn small icon" title="Verwijderen" onclick={() => remove(m)}>🗑</button>
        </li>
      {/each}
    </ul>
  {/if}
</div>
