<script>
  import { api, fmtDue } from '../api.js'
  import TaskForm from '../components/TaskForm.svelte'
  import WhoDidIt from '../components/WhoDidIt.svelte'

  let { members = [], currentMember = null, onrefresh } = $props()

  let instances = $state([])
  let tasks = $state([])
  let filter = $state('open')
  let loading = $state(true)
  let error = $state('')

  // modals
  let formOpen = $state(false)
  let editTask = $state(null) // null = create
  let pendingComplete = $state(null) // instance awaiting "who did it"
  let completing = $state(false)

  async function load() {
    loading = true
    error = ''
    try {
      const [insts, tsks] = await Promise.all([
        api.get('/api/v1/instances/open'),
        api.get('/api/v1/tasks')
      ])
      instances = insts
      tasks = tsks
      onrefresh?.()
    } catch (e) {
      error = e.message
    } finally {
      loading = false
    }
  }
  load()

  const isToday = (iso) => {
    const d = new Date(iso)
    const n = new Date()
    return d.getFullYear() === n.getFullYear() && d.getMonth() === n.getMonth() && d.getDate() === n.getDate()
  }
  const isOverdue = (i) => i.status === 'overdue'
  const isDueToday = (i) => i.status === 'pending' && isToday(i.due_at)

  const visible = $derived(
    filter === 'overdue'
      ? instances.filter(isOverdue)
      : filter === 'today'
        ? instances.filter(isDueToday)
        : instances
  )

  const unitNL = { hour: 'uur', day: 'dag', week: 'week', month: 'maand' }

  const statusNL = { pending: 'open', overdue: 'te laat', done: 'klaar' }

  const recurrenceLabel = (t) => {
    if (t.type !== 'recurring' || !t.recurrence_type) return 'eenmalig'
    if (t.recurrence_type === 'interval') {
      const n = t.interval_value
      const unit = unitNL[t.interval_unit] || t.interval_unit
      const plural = unit === 'uur' ? (n > 1 ? 'uur' : 'uur') : n > 1 ? unit + (unit.endsWith('dag') ? 'en' : unit === 'week' ? 'en' : unit === 'maand' ? 'en' : 'en') : unit
      return `elke ${n} ${n > 1 ? plural : unit}`
    }
    return `schema: ${t.cron}`
  }

  const assignLabel = { rotate: 'auto: de beurt', random: 'auto: willekeurig', least: 'auto: minst vaak gedaan' }

  function askWho(inst) {
    pendingComplete = inst
  }

  async function confirmComplete(memberId) {
    if (!pendingComplete || completing) return
    completing = true
    error = ''
    try {
      await api.post(`/api/v1/instances/${pendingComplete.id}/complete`, {
        member_id: memberId
      })
      pendingComplete = null
      await load()
    } catch (e) {
      error = e.message
      pendingComplete = null
      await load()
    } finally {
      completing = false
    }
  }

  async function removeTask(t) {
    if (!confirm(`Taak "${t.title}" en de geschiedenis verwijderen?`)) return
    try {
      await api.del(`/api/v1/tasks/${t.id}`)
      await load()
    } catch (e) {
      error = e.message
    }
  }
</script>

{#if error}<div class="error-banner">{error}</div>{/if}

<div class="card">
    <div class="row" style="justify-content: space-between">
    <div class="row" style="gap: 6px">
      {#each ['open', 'today', 'overdue'] as f (f)}
        <button class="btn small" class:primary={filter === f} onclick={() => (filter = f)}>
          {f === 'open' ? 'Alle open' : f === 'today' ? 'Vandaag' : 'Te laat'}
        </button>
      {/each}
    </div>
    <button class="btn primary" onclick={() => { editTask = null; formOpen = true }}>
      + Nieuwe taak
    </button>
  </div>

  {#if loading}
    <p class="empty">Even geduld…</p>
  {:else if visible.length === 0}
    <p class="empty">Niets te doen hier 🎉</p>
  {:else}
    <ul class="list">
      {#each visible as inst (inst.id)}
        <li>
          <input
            type="checkbox"
            title="Afvinken — kies wie het deed"
            onclick={(e) => { e.preventDefault(); askWho(inst) }}
          />
          <div class="grow">
            <div>
              {inst.task_title}
              {#if inst.assignee}
                <span class="muted">→ {inst.assignee.name}</span>
              {/if}
            </div>
            <div class="due" class:overdue={isOverdue(inst)} class:today={isDueToday(inst)}>
              {fmtDue(inst.due_at)}
            </div>
          </div>
          <span class="badge" class:overdue={isOverdue(inst)} class:today={isDueToday(inst)}>
            {statusNL[inst.status] || inst.status}
          </span>
        </li>
      {/each}
    </ul>
  {/if}
</div>

<div class="card">
  <div class="row" style="justify-content: space-between">
    <h2 style="margin: 0">Alle taken</h2>
    <span class="muted">Tik op een taak om het schema te bewerken</span>
  </div>
  {#if tasks.length === 0}
    <p class="empty">Nog geen taken aangemaakt.</p>
  {:else}
    <ul class="list">
      {#each tasks as t (t.id)}
        <li>
          <button class="btn small" onclick={() => { editTask = t; formOpen = true }}>✎ Bewerken</button>
          <div class="grow">
            <div>
              {t.title}
              {#if t.description}<div class="muted">{t.description}</div>{/if}
            </div>
            <div class="due" class:overdue={t.next_instance && isOverdue(t.next_instance)}>
              {t.next_instance ? 'volgende: ' + fmtDue(t.next_instance.due_at) : ''}
            </div>
          </div>
          <span class="badge">{recurrenceLabel(t)}</span>
          {#if assignLabel[t.assign_mode]}
            <span class="badge">{assignLabel[t.assign_mode]}</span>
          {/if}
          <button class="btn small icon" title="Verwijderen" onclick={() => removeTask(t)}>🗑</button>
        </li>
      {/each}
    </ul>
  {/if}
</div>

<TaskForm
  open={formOpen}
  task={editTask}
  {members}
  onclose={() => (formOpen = false)}
  onsaved={load}
/>

<WhoDidIt
  open={!!pendingComplete}
  title={pendingComplete ? `Wie heeft “${pendingComplete.task_title}” gedaan?` : ''}
  {members}
  disabled={completing}
  onpick={confirmComplete}
  onclose={() => (pendingComplete = null)}
/>
