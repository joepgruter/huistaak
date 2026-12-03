<script>
  import Modal from './Modal.svelte'
  import { api } from '../api.js'

  let { open = false, task = null, members = [], onclose = () => {}, onsaved = () => {} } = $props()

  let title = $state('')
  let description = $state('')
  let ttype = $state('single')
  let recurrenceType = $state('interval')
  let intervalValue = $state(1)
  let intervalUnit = $state('day')
  let cron = $state('0 9 * * 1')
  let assignMode = $state('manual')
  let assigneeId = $state('')
  let dueAt = $state('')
  let error = $state('')

  function toLocalInput(iso) {
    if (!iso) return ''
    const d = new Date(iso)
    const pad = (n) => String(n).padStart(2, '0')
    return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}T${pad(d.getHours())}:${pad(d.getMinutes())}`
  }

  $effect(() => {
    if (open) {
      error = ''
      if (task) {
        title = task.title
        description = task.description || ''
        ttype = task.type
        recurrenceType = task.recurrence_type || 'interval'
        intervalValue = task.interval_value || 1
        intervalUnit = task.interval_unit || 'day'
        cron = task.cron || '0 9 * * 1'
        assignMode = task.assign_mode || 'manual'
        assigneeId = task.assignee_id ? String(task.assignee_id) : ''
        dueAt = task.next_instance ? toLocalInput(task.next_instance.due_at) : ''
      } else {
        title = description = dueAt = ''
        ttype = 'single'
        recurrenceType = 'interval'
        intervalValue = 1
        intervalUnit = 'day'
        cron = '0 9 * * 1'
        assignMode = 'manual'
        assigneeId = ''
      }
    }
  })

  async function save(e) {
    e.preventDefault()
    error = ''
    const body = {
      title: title.trim(),
      description: description.trim(),
      type: ttype,
      assign_mode: assignMode,
      assignee_id: assignMode === 'manual' && assigneeId ? Number(assigneeId) : null
    }
    if (ttype === 'recurring') {
      body.recurrence_type = recurrenceType
      if (recurrenceType === 'interval') {
        body.interval_value = Number(intervalValue)
        body.interval_unit = intervalUnit
      } else {
        body.cron = cron.trim()
      }
    } else if (dueAt) {
      body.due_at = new Date(dueAt).toISOString()
    }
    try {
      if (task) await api.patch(`/api/v1/tasks/${task.id}`, body)
      else await api.post('/api/v1/tasks', body)
      onsaved()
      onclose()
    } catch (err) {
      error = err.message
    }
  }
</script>

<Modal {open} title={task ? 'Taak bewerken' : 'Nieuwe taak'} {onclose}>
  <form onsubmit={save}>
    <div class="form-field">
      <label for="tf-title">Titel</label>
      <input id="tf-title" bind:value={title} required placeholder="bijv. Planten water geven" />
    </div>

    <div class="form-field">
      <label for="tf-desc">Omschrijving (optioneel)</label>
      <textarea id="tf-desc" bind:value={description} placeholder="Extra aanwijzingen…"></textarea>
    </div>

    <div class="form-field">
      <label>Soort</label>
      <div class="row" style="gap: 6px">
        <button type="button" class="btn" class:primary={ttype === 'single'} onclick={() => (ttype = 'single')}>
          Eenmalig
        </button>
        <button type="button" class="btn" class:primary={ttype === 'recurring'} onclick={() => (ttype = 'recurring')}>
          Herhalend
        </button>
      </div>
    </div>

    {#if ttype === 'recurring'}
      <div class="form-field">
        <label>Herhaalt</label>
        <div class="row" style="gap: 6px">
          <button type="button" class="btn" class:primary={recurrenceType === 'interval'} onclick={() => (recurrenceType = 'interval')}>
            Elke N…
          </button>
          <button type="button" class="btn" class:primary={recurrenceType === 'calendar'} onclick={() => (recurrenceType = 'calendar')}>
            Volgens schema
          </button>
        </div>
      </div>

      {#if recurrenceType === 'interval'}
        <div class="form-grid">
          <div class="form-field">
            <label for="tf-iv">Elke</label>
            <input id="tf-iv" type="number" min="1" bind:value={intervalValue} />
          </div>
          <div class="form-field">
            <label for="tf-iu">Eenheid</label>
            <select id="tf-iu" bind:value={intervalUnit}>
              <option value="hour">uur</option>
              <option value="day">dag(en)</option>
              <option value="week">week/weken</option>
              <option value="month">maand(en)</option>
            </select>
          </div>
        </div>
        <p class="hint">De volgende datum wordt gepland vanaf het moment dat de taak wordt afgevinkt.</p>
      {:else}
        <div class="form-field">
          <label for="tf-cron">Schema (cron)</label>
          <input id="tf-cron" bind:value={cron} placeholder="0 9 * * 1" />
          <p class="hint">
            minuut uur dag maand weekdag — bijv. <code>0 9 * * 1</code> = elke maandag 09:00,
            <code>0 8 1 * *</code> = de 1e van de maand om 08:00.
          </p>
        </div>
      {/if}
    {:else}
      <div class="form-field">
        <label for="tf-due">Deadline (optioneel)</label>
        <input id="tf-due" type="datetime-local" bind:value={dueAt} />
      </div>
    {/if}

    <div class="form-field">
      <label>Toewijzing</label>
      <div class="row" style="gap: 6px">
        <button type="button" class="btn" class:primary={assignMode === 'manual'} onclick={() => (assignMode = 'manual')}>Handmatig</button>
        <button type="button" class="btn" class:primary={assignMode === 'rotate'} onclick={() => (assignMode = 'rotate')}>De beurt</button>
        <button type="button" class="btn" class:primary={assignMode === 'random'} onclick={() => (assignMode = 'random')}>Willekeurig</button>
        <button type="button" class="btn" class:primary={assignMode === 'least'} onclick={() => (assignMode = 'least')}>Minst vaak gedaan</button>
      </div>
    </div>

    {#if assignMode === 'manual'}
      <div class="form-field">
        <label for="tf-as">Toegewezen aan</label>
        <select id="tf-as" bind:value={assigneeId}>
          <option value="">Iedereen</option>
          {#each members as m (m.id)}
            <option value={m.id}>{m.name}</option>
          {/each}
        </select>
      </div>
    {:else}
      <p class="hint" style="margin-bottom: 10px">
        Elk moment wordt automatisch toegewezen zodra het gepland wordt.
        <strong>De beurt</strong> gaat rondjes door alle huisgenoten,
        <strong>Willekeurig</strong> kiest er eentje, en <strong>Minst vaak
        gedaan</strong> kiest wie deze taak het minst vaak heeft afgevinkt.
        Iedereen kan de taak alsnog afvinken.
      </p>
    {/if}

    {#if error}<div class="error-banner">{error}</div>{/if}

    <div class="row" style="justify-content: flex-end; margin-top: 4px">
      <button type="button" class="btn" onclick={onclose}>Annuleren</button>
      <button type="submit" class="btn primary">{task ? 'Wijzigingen opslaan' : 'Taak aanmaken'}</button>
    </div>
  </form>
</Modal>
