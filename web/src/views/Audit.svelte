<script>
  import { api, fmtDue } from '../api.js'

  let { members = [], onrefresh } = $props()

  let entries = $state([])
  let loading = $state(true)
  let error = $state('')
  let entityFilter = $state('')
  let memberFilter = $state('')
  let limit = $state(200)

  async function load() {
    loading = true
    error = ''
    try {
      const params = new URLSearchParams({ limit: String(limit) })
      if (entityFilter) params.set('entity_type', entityFilter)
      if (memberFilter) params.set('member_id', memberFilter)
      entries = await api.get(`/api/v1/audit?${params.toString()}`)
    } catch (e) {
      error = e.message
    } finally {
      loading = false
    }
  }
  load()

  function reload() {
    load()
    onrefresh?.()
  }

  const entityBadge = {
    member: { label: 'huisgenoot', color: 'var(--b06cff, #b06cff)' },
    task: { label: 'taak', color: 'var(--accent)' },
    instance: { label: 'taakbeurt', color: 'var(--accent2)' },
    shopping: { label: 'boodschappen', color: 'var(--warn)' }
  }

  const actionVerb = {
    create: 'aangemaakt',
    update: 'gewijzigd',
    delete: 'verwijderd',
    complete: 'afgevinkt',
    reopen: 'heropend',
    check: 'aangevinkt',
    uncheck: 'uitgevinkt',
    clear_checked: 'aangevinkte items gewist',
    reorder: 'herordend',
    schedule: 'volgende beurt gepland voor',
    reschedule: 'opnieuw gepland',
    activate: 'geactiveerd',
    deactivate: 'gedeactiveerd'
  }

  function fmtAt(iso) {
    const d = new Date(iso)
    return d.toLocaleDateString([], { day: 'numeric', month: 'short' }) + ' ' +
      d.toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' })
  }

  function colorFor(name) {
    return members.find((m) => m.name === name)?.color || 'var(--accent)'
  }

  function detailsText(e) {
    if (!e.details) return ''
    const bits = []
    if (e.details.name) bits.push(e.details.name)
    if (e.details.title) bits.push(e.details.title)
    if (e.details.quantity) bits.push(`(${e.details.quantity})`)
    if (e.details.store) bits.push(`@ ${e.details.store}`)
    if (e.details.category) bits.push(`[${e.details.category}]`)
    if (e.details.removed !== undefined) bits.push(`${e.details.removed} item(s)`)
    if (e.details.completed_by) bits.push(`door huisgenoot #${e.details.completed_by}`)
    if (e.details.due_at || e.details.next_due_at) {
      const d = e.details.next_due_at || e.details.due_at
      bits.push(fmtDue(d))
    }
    return bits.join(' ')
  }
</script>

{#if error}<div class="error-banner">{error}</div>{/if}

<div class="card">
  <div class="row" style="justify-content: space-between">
    <h2 style="margin: 0">Logboek</h2>
    <div class="row" style="gap: 6px">
      <select bind:value={entityFilter} onchange={reload}>
        <option value="">alle soorten</option>
        <option value="member">huisgenoten</option>
        <option value="task">taken</option>
        <option value="instance">taakbeurten</option>
        <option value="shopping">boodschappen</option>
      </select>
      <select bind:value={memberFilter} onchange={reload}>
        <option value="">alle huisgenoten</option>
        {#each members as m (m.id)}
          <option value={m.id}>{m.name}</option>
        {/each}
      </select>
      <button class="btn small" onclick={reload}>Verversen</button>
    </div>
  </div>

  {#if loading}
    <p class="empty">Even geduld…</p>
  {:else if entries.length === 0}
    <p class="empty">Nog geen wijzigingen vastgelegd.</p>
  {:else}
    <table>
      <thead>
        <tr><th>Wanneer</th><th>Wie</th><th>Wat</th><th>Soort</th><th>Details</th></tr>
      </thead>
      <tbody>
        {#each entries as e (e.id)}
          <tr>
            <td class="muted" style="white-space: nowrap">{fmtAt(e.at)}</td>
            <td style="white-space: nowrap">
              {#if e.member_name}
                <span class="dot" style="background:{colorFor(e.member_name)}; width: 9px; height: 9px"></span>
                {e.member_name}
              {:else}
                <span class="muted">—</span>
              {/if}
              <span class="badge">{e.source}</span>
            </td>
            <td>{actionVerb[e.action] || e.action}</td>
            <td>
              <span class="badge">{entityBadge[e.entity_type]?.label || e.entity_type} #{e.entity_id}</span>
            </td>
            <td class="muted">{detailsText(e)}</td>
          </tr>
        {/each}
      </tbody>
    </table>
  {/if}
</div>
