<script>
  import { api, fmtDue } from '../api.js'

  let summary = $state(null)
  let leaderboard = $state([])
  let activity = $state([])
  let overdue = $state({ items: [], tasks: [] })
  let error = $state('')

  async function load() {
    error = ''
    try {
      const [s, lb, act, od] = await Promise.all([
        api.get('/api/v1/analytics/summary'),
        api.get('/api/v1/analytics/leaderboard?days=30'),
        api.get('/api/v1/analytics/activity?days=30'),
        api.get('/api/v1/analytics/overdue')
      ])
      summary = s
      leaderboard = lb.entries || []
      activity = act.activity || []
      overdue = od
    } catch (e) {
      error = e.message
    }
  }
  load()

  const maxActivity = $derived(Math.max(1, ...activity.map((a) => a.total)))
  const maxLB = $derived(Math.max(1, ...leaderboard.map((e) => e.completions)))
  const maxLate = $derived(Math.max(1, ...overdue.tasks.map((t) => t.avg_late_hours || 0)))
</script>

{#if error}<div class="error-banner">{error}</div>{/if}

{#if summary}
  <div class="stats" style="margin-bottom: 14px">
    <div class="stat"><div class="num">{summary.completed_total}</div><div class="label">Afvinkjes (totaal)</div></div>
    <div class="stat"><div class="num">{summary.completed_last_7d}</div><div class="label">Afgelopen 7 dagen</div></div>
    <div class="stat"><div class="num">{summary.completed_last_30d}</div><div class="label">Afgelopen 30 dagen</div></div>
    <div class="stat"><div class="num" style="color: {summary.overdue_now ? 'var(--danger)' : 'var(--accent2)'}">{summary.overdue_now}</div><div class="label">Nu te laat</div></div>
    <div class="stat"><div class="num">{summary.pending_open}</div><div class="label">Open taken</div></div>
    <div class="stat"><div class="num">{summary.shopping_unchecked}</div><div class="label">Boodschappen te kopen</div></div>
  </div>
{/if}

<div class="card">
  <h2>Wie deed wat — afgelopen 30 dagen</h2>
  {#if leaderboard.length === 0}
    <p class="empty">Nog geen gegevens.</p>
  {:else}
    <ul class="list">
      {#each leaderboard as e (e.member_id)}
        <li>
          <span class="dot" style="background: {e.color || 'var(--accent)'}"></span>
          <div class="grow" style="min-width: 90px">{e.name}</div>
          <div class="bar-wrap"><div class="bar" style="width: {(e.completions / maxLB) * 100}%"></div></div>
          <span class="badge">{e.completions}</span>
        </li>
      {/each}
    </ul>
  {/if}
</div>

<div class="card">
  <h2>Afvinkjes per dag — afgelopen 30 dagen</h2>
  {#if activity.length === 0}
    <p class="empty">Nog geen activiteit.</p>
  {:else}
    <div class="row" style="align-items: flex-end; gap: 4px; height: 120px; padding-top: 8px">
      {#each activity as a (a.date)}
        <div
          style="flex: 1; min-width: 8px; max-width: 26px; background: linear-gradient(#79a8e2, #3a76c4); border-radius: 4px 4px 0 0; box-shadow: inset 0 1px 0 rgba(255,255,255,0.4); height: {(a.total / maxActivity) * 100}%"
          title="{a.date}: {a.total} afgevinkt"
        ></div>
      {/each}
    </div>
    <div class="row muted" style="justify-content: space-between; margin-top: 6px">
      <span>{activity[0]?.date}</span>
      <span>{activity[activity.length - 1]?.date}</span>
    </div>
  {/if}
</div>

<div class="card">
  <h2>Nu te laat</h2>
  {#if overdue.items.length === 0}
    <p class="empty">Niets te laat 🎉</p>
  {:else}
    <ul class="list">
      {#each overdue.items as it (it.instance_id)}
        <li>
          <div class="grow">
            {it.task_title}
            {#if it.assignee}<span class="muted">→ {it.assignee}</span>{/if}
          </div>
          <span class="due overdue">{fmtDue(it.due_at)}</span>
        </li>
      {/each}
    </ul>
  {/if}
</div>

{#if overdue.tasks.length > 0}
  <div class="card">
    <h2>Op tijd presteren per taak</h2>
    <table>
      <thead>
        <tr><th>Taak</th><th>Klaar</th><th>Op tijd</th><th>Gem. te laat</th><th>Max te laat</th></tr>
      </thead>
      <tbody>
        {#each overdue.tasks as t (t.task_id)}
          <tr>
            <td>{t.title}</td>
            <td>{t.completions}</td>
            <td>{t.on_time_pct.toFixed(0)}%</td>
            <td>{t.avg_late_hours < 1 ? '<1h' : t.avg_late_hours.toFixed(0) + 'h'}</td>
            <td>{t.max_late_hours < 1 ? '<1h' : t.max_late_hours.toFixed(0) + 'h'}</td>
          </tr>
        {/each}
      </tbody>
    </table>
  </div>
{/if}
