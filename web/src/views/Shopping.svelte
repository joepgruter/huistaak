<script>
  import { api, fmtDue } from '../api.js'

  let { members = [], currentMember = null, onrefresh } = $props()

  let items = $state([])
  let loading = $state(true)
  let error = $state('')

  let name = $state('')
  let quantity = $state('')
  let category = $state('')
  let storeName = $state('')

  async function load() {
    loading = true
    error = ''
    try {
      items = await api.get('/api/v1/shopping?include_checked=true')
      onrefresh?.()
    } catch (e) {
      error = e.message
    } finally {
      loading = false
    }
  }
  load()

  const open = $derived(items.filter((i) => !i.checked))
  const checked = $derived(items.filter((i) => i.checked))
  const grouped = $derived(
    open.reduce((acc, it) => {
      const key = it.category || 'Other'
      ;(acc[key] ||= []).push(it)
      return acc
    }, {})
  )

  // Autocomplete suggestions: every value ever entered (kept in localStorage so
  // deleted items keep contributing) plus values from current items.
  function remembered(key) {
    try {
      return JSON.parse(localStorage.getItem(key)) || []
    } catch {
      return []
    }
  }
  function remember(key, value) {
    if (!value) return
    const list = remembered(key)
    if (!list.includes(value)) {
      localStorage.setItem(key, JSON.stringify([...list, value]))
    }
  }
  const distinct = (arr) => [...new Set(arr.filter(Boolean))].sort()
  const categorySuggestions = $derived(
    distinct([...remembered('huistaak_categories'), ...items.map((i) => i.category)])
  )
  const storeSuggestions = $derived(
    distinct([...remembered('huistaak_stores'), ...items.map((i) => i.store)])
  )

  async function add(e) {
    e.preventDefault()
    error = ''
    try {
      await api.post('/api/v1/shopping', {
        name: name.trim(),
        quantity: quantity.trim(),
        category: category.trim(),
        store: storeName.trim(),
        created_by: currentMember ? currentMember.id : null
      })
      remember('huistaak_categories', category.trim())
      remember('huistaak_stores', storeName.trim())
      name = quantity = category = storeName = ''
      await load()
    } catch (err) {
      error = err.message
    }
  }

  async function check(it, checkedVal) {
    try {
      await api.post(`/api/v1/shopping/${it.id}/check`, {
        checked: checkedVal,
        member_id: currentMember ? currentMember.id : null
      })
      await load()
    } catch (e) {
      error = e.message
    }
  }

  async function remove(it) {
    try {
      await api.del(`/api/v1/shopping/${it.id}`)
      await load()
    } catch (e) {
      error = e.message
    }
  }

  async function clearChecked() {
    try {
      await api.post('/api/v1/shopping/clear-checked')
      await load()
    } catch (e) {
      error = e.message
    }
  }
</script>

{#if error}<div class="error-banner">{error}</div>{/if}

<div class="card">
  <h2>Item toevoegen</h2>
  <form class="inline" onsubmit={add}>
    <input class="grow" placeholder="Artikel" bind:value={name} required />
    <input placeholder="Hoeveelheid (bv. 2 L)" style="width: 110px" bind:value={quantity} />
    <input placeholder="Categorie" style="width: 120px" list="category-options" bind:value={category} />
    <input placeholder="Winkel" style="width: 120px" list="store-options" bind:value={storeName} />
    <button class="btn primary" type="submit">Toevoegen</button>
  </form>
  <datalist id="category-options">
    {#each categorySuggestions as c (c)}<option value={c} />{/each}
  </datalist>
  <datalist id="store-options">
    {#each storeSuggestions as s (s)}<option value={s} />{/each}
  </datalist>

  {#if loading}
    <p class="empty">Even geduld…</p>
  {:else if open.length === 0}
    <p class="empty">De boodschappenlijst is leeg 🛒</p>
  {:else}
    {#each Object.entries(grouped) as [cat, list] (cat)}
      <h3>{cat}</h3>
      <ul class="list">
        {#each list as it (it.id)}
          <li>
            <input type="checkbox" title="Check off" onchange={(e) => check(it, e.target.checked)} />
            <div class="grow">
              <div>
                {it.name}
                {#if it.quantity}<span class="muted">· {it.quantity}</span>{/if}
                {#if it.store}<span class="badge">{it.store}</span>{/if}
              </div>
            </div>
            <button class="btn small icon" title="Verwijderen" onclick={() => remove(it)}>🗑</button>
          </li>
        {/each}
      </ul>
    {/each}
  {/if}
</div>

{#if checked.length > 0}
  <div class="card">
    <div class="row" style="justify-content: space-between">
      <h2>Aangevinkt ({checked.length})</h2>
      <button class="btn small" onclick={clearChecked}>Aangevinkte wissen</button>
    </div>
    <ul class="list">
      {#each checked as it (it.id)}
        <li>
          <input type="checkbox" checked title="Uncheck" onchange={(e) => check(it, e.target.checked)} />
          <div class="grow" style="opacity: 0.65">
            <div>{it.name}{#if it.quantity}<span class="muted">· {it.quantity}</span>{/if}</div>
            <div class="muted">
              {#if it.checked_by_member}door {it.checked_by_member.name} · {/if}{it.checked_at ? fmtDue(it.checked_at) : ''}
            </div>
          </div>
        </li>
      {/each}
    </ul>
  </div>
{/if}
