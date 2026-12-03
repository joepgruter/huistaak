<script>
  import '@fontsource/kalam/latin-400.css'
  import '@fontsource/kalam/latin-700.css'
  import { api } from '../api.js'
  import TaskForm from '../components/TaskForm.svelte'
  import WhoDidIt from '../components/WhoDidIt.svelte'
  import NoteRow from '../components/NoteRow.svelte'

  let { members = [], currentMember = null, onrefresh, onexit } = $props()

  let sheet = $state('taken') // 'taken' | 'boodschappen'
  let dateLabel = $state('')
  // Items loaded as open. Completed items are updated IN PLACE so they never
  // move; newly scheduled occurrences only appear after an explicit refresh.
  let openItems = $state([])
  // Already-completed-today items from the server snapshot ("vandaag klaar").
  let doneAtLoad = $state([])
  // Shopping rows for the boodschappen sheet (row objects share the NoteRow
  // shape; realId is the shopping item id).
  let groceryRows = $state([])
  let groceryName = $state('')
  let groceryQty = $state('')
  let loading = $state(true)
  let error = $state('')

  // modals / session state
  let formOpen = $state(false)
  let pendingComplete = $state(null) // { type, item, mark }
  let completing = $state(false)
  let sessionMember // undefined = keep asking, number/null = attribute automatically

  const openCount = $derived(openItems.filter((i) => i.status !== 'done').length)
  const groceryCount = $derived(groceryRows.filter((i) => i.status !== 'done').length)

  function shopToRow(s) {
    return {
      id: 'winkel-' + s.id, // unique DOM key
      realId: s.id,
      isGrocery: true,
      task_title: s.quantity ? `${s.name} (${s.quantity})` : s.name,
      status: s.checked ? 'done' : 'pending',
      mark_kind: s.checked ? (s.mark_kind || 'strike') : '',
      mark_points: s.mark_points || [],
      completed_by_member: s.checked_by_member || null,
      due_at: s.checked_at || null
    }
  }

  async function load() {
    loading = true
    error = ''
    try {
      const [d, items] = await Promise.all([
        api.get('/api/v1/notepad'),
        api.get('/api/v1/shopping?include_checked=true')
      ])
      dateLabel = new Date(d.date + 'T12:00:00').toLocaleDateString('nl-NL', {
        weekday: 'long',
        day: 'numeric',
        month: 'long'
      })
      openItems = d.open
      doneAtLoad = d.done
      groceryRows = items.map(shopToRow)
      onrefresh?.()
    } catch (e) {
      error = e.message
    } finally {
      loading = false
    }
  }
  load()

  function markComplete(item, mark) {
    const type = item.isGrocery ? 'shopping' : 'task'
    if (sessionMember === undefined) {
      pendingComplete = { type, item, mark }
      return
    }
    applyCompletion(item, mark, sessionMember)
  }

  // Update the item in place — the row keeps its position on the paper.
  function applyCompletion(item, mark, memberId) {
    item.status = 'done'
    item.mark_kind = mark.kind
    item.mark_points = mark.points
    item.completed_at = new Date().toISOString()
    item.completed_by = memberId ?? null
    item.completed_by_member = memberId
      ? members.find((m) => m.id === memberId) || null
      : null
  }

  async function confirmComplete(memberId, rememberChecked = false) {
    if (!pendingComplete || completing) return
    completing = true
    error = ''
    const { type, item, mark } = pendingComplete
    try {
      if (type === 'shopping') {
        await api.post(`/api/v1/shopping/${item.realId}/check`, {
          checked: true,
          member_id: memberId
        })
      } else {
        await api.post(`/api/v1/instances/${item.id}/complete`, {
          member_id: memberId,
          mark: { kind: mark.kind, points: mark.points }
        })
      }
      if (rememberChecked) sessionMember = memberId
      applyCompletion(item, mark, memberId)
      pendingComplete = null
    } catch (e) {
      error = e.message
      pendingComplete = null
      await load()
    } finally {
      completing = false
    }
  }

  async function addGrocery(e) {
    e.preventDefault()
    if (!groceryName.trim()) return
    error = ''
    try {
      const created = await api.post('/api/v1/shopping', {
        name: groceryName.trim(),
        quantity: groceryQty.trim(),
        created_by: currentMember ? currentMember.id : null
      })
      groceryRows = [...groceryRows, shopToRow(created)]
      groceryName = groceryQty = ''
    } catch (err) {
      error = err.message
    }
  }
</script>

{#if error}<div class="error-banner">{error}</div>{/if}

<div class="notepad-wrap">
  <div class="notepad-stack">
    <div class="notepad-paper">
      <!-- colored tabs, hanging down from the top edge -->
      <div class="notepad-tabs">
        <button class="np-tab taken" class:active={sheet === 'taken'} onclick={() => (sheet = 'taken')}>
          Taken {#if openCount}<span class="np-tab-count">{openCount}</span>{/if}
        </button>
        <button class="np-tab boodschappen" class:active={sheet === 'boodschappen'} onclick={() => (sheet = 'boodschappen')}>
          Boodschappen {#if groceryCount}<span class="np-tab-count">{groceryCount}</span>{/if}
        </button>
      </div>

      <div class="notepad-lines">
        <div class="notepad-head">
          <span class="np-date">{dateLabel}</span>
          <span class="np-count">{sheet === 'taken' ? `${openCount} te doen` : `${groceryCount} te kopen`}</span>
        </div>

        {#if loading}
          <p class="np-empty">even geduld…</p>
        {:else if sheet === 'taken'}
          {#each openItems as item (item.id)}
            <NoteRow {item} oncomplete={markComplete} />
          {:else}
            <p class="np-empty">niets meer te doen — fijne dag! ☕</p>
          {/each}

          {#if doneAtLoad.length}
            <div class="np-done-divider">vandaag klaar</div>
            {#each doneAtLoad as item (item.id)}
              <NoteRow {item} done />
            {/each}
          {/if}
        {:else}
          {#each groceryRows as item (item.id)}
            <NoteRow {item} oncomplete={markComplete} />
          {:else}
            <p class="np-empty">de boodschappenlijst is leeg 🛒</p>
          {/each}

          <form class="np-add" onsubmit={addGrocery}>
            <input class="np-add-name" placeholder="wat moet er nog gekocht worden?" bind:value={groceryName} />
            <input class="np-add-qty" placeholder="hoeveelheid" bind:value={groceryQty} />
            <button class="btn small primary" type="submit" disabled={completing}>er bij</button>
          </form>
          <p class="np-hint">volledig beheren (winkel, categorie, wissen) kan op het Boodschappen-tabblad</p>
        {/if}
      </div>
    </div>
  </div>

  <div class="np-actions">
    {#if sheet === 'taken'}
      <button class="btn" onclick={() => (formOpen = true)}>＋ taak toevoegen</button>
    {/if}
    <button class="btn" onclick={load} disabled={loading}>⟳ verversen</button>
    <span class="muted">tik op het hokje om af te vinken · sleep over een regel om door te strepen</span>
  </div>
</div>

<!-- small exit button, bottom-right corner -->
<button class="np-exit" title="Terug naar de app" onclick={() => onexit?.()}>‹ app</button>

<TaskForm open={formOpen} task={null} {members} onclose={() => (formOpen = false)} onsaved={load} />

<WhoDidIt
  open={!!pendingComplete}
  title={pendingComplete ? `Wie heeft “${pendingComplete.item.task_title}” gedaan?` : ''}
  {members}
  disabled={completing}
  remember
  onpick={confirmComplete}
  onclose={() => (pendingComplete = null)}
/>

<style>
  .notepad-wrap {
    width: 100%;
    max-width: 1600px;
    margin: 0 auto;
  }

  /* The cover gives the page a single, clear physical context. */
  .notepad-stack {
    position: relative;
    padding: 8px;
    border: 1px solid rgba(26, 38, 31, 0.75);
    border-radius: 12px 20px 16px 12px;
    background: linear-gradient(145deg, #59675e 0%, #46564d 42%, #39483f 100%);
    box-shadow:
      0 2px 3px rgba(16, 24, 19, 0.3),
      0 22px 48px -18px rgba(10, 17, 13, 0.72),
      inset 0 1px 0 rgba(255, 255, 255, 0.16),
      inset 0 -1px 0 rgba(0, 0, 0, 0.2);
  }
  .notepad-stack::before {
    content: '';
    position: absolute;
    inset: 4px;
    border: 1px solid rgba(240, 239, 223, 0.12);
    border-radius: 8px 16px 12px 8px;
    pointer-events: none;
  }

  /* Warm, matte stock with a restrained binding gutter and edge falloff. */
  .notepad-paper {
    position: relative;
    z-index: 1;
    padding: 0 34px 40px 66px;
    border-radius: 3px 11px 7px 3px;
    background:
      linear-gradient(90deg, rgba(119, 103, 75, 0.075), rgba(255, 255, 255, 0.06) 34px, transparent 58px),
      radial-gradient(110% 50% at 50% 0%, rgba(255, 255, 255, 0.65), transparent 78%),
      linear-gradient(180deg, #fbf8ef 0%, #f7f3e8 58%, #f3efe3 100%);
    box-shadow:
      inset 0 0 0 1px rgba(113, 99, 69, 0.14),
      inset 0 1px 0 rgba(255, 255, 255, 0.78),
      inset 12px 0 18px -18px rgba(54, 48, 34, 0.72),
      inset -10px 0 18px -18px rgba(54, 48, 34, 0.35),
      inset 0 -12px 20px -20px rgba(54, 48, 34, 0.5);
    overflow: hidden;
    min-height: calc(100vh - 140px);
  }

  /* Small punched holes sit inside the shaded binding gutter. */
  .notepad-paper::before {
    content: '';
    position: absolute;
    top: 34px;
    bottom: 34px;
    left: 13px;
    width: 22px;
    background: radial-gradient(
      ellipse at 11px 50%,
      rgba(54, 62, 57, 0.76) 0 3.8px,
      rgba(74, 81, 73, 0.66) 4.4px 6px,
      rgba(255, 255, 255, 0.58) 6.4px 7.3px,
      rgba(117, 104, 76, 0.16) 7.8px,
      transparent 8.4px
    );
    background-size: 22px 58px;
    background-repeat: repeat-y;
    pointer-events: none;
  }

  /* Fine blue rules and a quiet red margin line. */
  .notepad-lines {
    position: relative;
    min-height: calc(100vh - 184px);
    background:
      linear-gradient(to right, transparent 0 28px, rgba(173, 101, 91, 0.34) 28px 29px, transparent 29px),
      repeating-linear-gradient(
        to bottom,
        transparent 0 33px,
        rgba(94, 126, 151, 0.17) 33px 33.8px,
        rgba(255, 255, 255, 0.34) 33.8px 34px
      );
  }

  /* Matte card-stock index tabs hang over the page edge. */
  .notepad-tabs {
    position: absolute;
    top: 0;
    right: 30px;
    z-index: 6;
    display: flex;
    gap: 9px;
    align-items: flex-start;
  }
  .np-tab {
    font-family: 'Kalam', 'Segoe Print', cursive;
    font-size: 15px;
    font-weight: 700;
    color: rgba(37, 49, 45, 0.9);
    height: 39px;
    padding: 2px 18px 0;
    border: 1px solid rgba(57, 67, 57, 0.16);
    border-top: 0;
    border-radius: 0 0 8px 8px;
    cursor: pointer;
    transform: translateY(-2px);
    transition: height 0.16s ease, transform 0.16s ease, box-shadow 0.16s ease;
    box-shadow:
      inset 0 1px 0 rgba(255, 255, 255, 0.48),
      inset 0 -1px 0 rgba(53, 65, 53, 0.12),
      0 2px 3px rgba(35, 44, 38, 0.13);
    opacity: 0.86;
  }
  .np-tab:last-child { transform: translateY(-2px); }
  .np-tab.taken {
    background: linear-gradient(180deg, #c3d3c4, #aebfae 76%, #a5b6a5);
  }
  .np-tab.boodschappen {
    background: linear-gradient(180deg, #e4c9a0, #d6b98c 76%, #ccb083);
  }
  .np-tab:hover { opacity: 1; }
  .np-tab.active {
    height: 47px;
    z-index: 3;
    opacity: 1;
    transform: translateY(0);
    box-shadow:
      inset 0 1px 0 rgba(255, 255, 255, 0.6),
      inset 0 -1px 0 rgba(53, 65, 53, 0.16),
      0 4px 8px rgba(35, 44, 38, 0.22);
  }
  .np-tab-count {
    display: inline-grid;
    min-width: 18px;
    height: 18px;
    place-items: center;
    margin-left: 5px;
    padding: 0 4px;
    border-radius: 9px;
    background: rgba(255, 255, 255, 0.42);
    color: rgba(37, 49, 45, 0.76);
    font: 600 11px/1 'Helvetica Neue', Helvetica, sans-serif;
  }

  .notepad-head {
    position: relative;
    z-index: 1;
    height: calc(2 * var(--rule, 34px));
    display: flex;
    align-items: flex-end;
    justify-content: flex-start;
    gap: 16px;
    padding-bottom: 2px;
    padding-right: 250px;
    margin: 0;
    font-family: Georgia, 'Times New Roman', serif;
    color: #394941;
  }
  .np-date { font-size: clamp(19px, 2.1vw, 25px); font-weight: 600; letter-spacing: 0.01em; }
  .np-count {
    margin-bottom: 4px;
    color: #7d8277;
    font: 500 11px/1.2 'Helvetica Neue', Helvetica, sans-serif;
    letter-spacing: 0.08em;
    text-transform: uppercase;
  }

  .np-empty {
    position: relative;
    z-index: 1;
    height: var(--rule, 34px);
    margin: 0;
    font-family: 'Kalam', 'Segoe Print', cursive;
    font-size: 20px;
    color: #74796f;
  }

  .np-done-divider {
    position: relative;
    z-index: 1;
    height: var(--rule, 34px);
    display: flex;
    align-items: flex-end;
    padding-bottom: 2px;
    font-family: 'Kalam', 'Segoe Print', cursive;
    font-size: 15px;
    color: #85877c;
  }

  /* handwritten quick-add row on the boodschappen sheet */
  .np-add {
    position: relative;
    z-index: 1;
    display: flex;
    align-items: flex-end;
    gap: 10px;
    height: var(--rule, 34px);
    margin-top: 6px;
  }
  .np-add input {
    font-family: 'Kalam', 'Segoe Print', cursive;
    font-size: 18px;
    color: #3b4c42;
    background: transparent;
    border: none;
    border-bottom: 1px solid rgba(87, 111, 97, 0.35);
    border-radius: 0;
    box-shadow: none;
    padding: 0 2px 1px;
  }
  .np-add input:focus {
    outline: none;
    border-bottom-color: #435b4c;
    box-shadow: none;
  }
  .np-add-name { flex: 1; min-width: 0; }
  .np-add-qty { width: 110px; flex-shrink: 0; }

  .np-hint {
    position: relative;
    z-index: 1;
    height: var(--rule, 34px);
    margin: 0;
    font-family: 'Kalam', 'Segoe Print', cursive;
    font-size: 13px;
    color: #99998d;
  }

  .np-actions {
    display: flex;
    align-items: center;
    gap: 10px;
    margin-top: 12px;
    justify-content: center;
    flex-wrap: wrap;
  }
  .np-actions :global(.btn) {
    border: 1px solid rgba(244, 241, 229, 0.2);
    border-radius: 6px;
    background: linear-gradient(180deg, #5c6b61, #435349);
    box-shadow: inset 0 1px 0 rgba(255, 255, 255, 0.17), 0 2px 4px rgba(13, 20, 16, 0.22);
    color: #f2f0e7;
    text-shadow: none;
  }
  .np-actions :global(.btn:hover) { background: linear-gradient(180deg, #67776c, #4a5b50); }
  .np-actions :global(.btn:active) { box-shadow: inset 0 1px 3px rgba(13, 20, 16, 0.3); }
  .np-actions :global(.muted) { color: rgba(240, 241, 231, 0.68); }
  .np-add :global(.btn) {
    border-color: rgba(61, 82, 68, 0.25);
    background: #e8e4d7;
    color: #435349;
    box-shadow: 0 1px 2px rgba(54, 49, 35, 0.12), inset 0 1px 0 rgba(255, 255, 255, 0.8);
    text-shadow: none;
  }

  /* --- exit button ----------------------------------------------------------- */
  .np-exit {
    position: fixed;
    right: 16px;
    bottom: 16px;
    z-index: 60;
    padding: 8px 12px;
    border-radius: 7px;
    font: 500 12px/1 'Helvetica Neue', Helvetica, sans-serif;
    letter-spacing: 0.02em;
    color: #f1efe5;
    background: linear-gradient(180deg, #59685e, #3d4d43);
    border: 1px solid rgba(28, 39, 32, 0.62);
    box-shadow:
      0 2px 6px rgba(13, 20, 16, 0.28),
      inset 0 1px 0 rgba(255, 255, 255, 0.17);
    cursor: pointer;
  }
  .np-exit:hover { background: linear-gradient(180deg, #66766b, #46574c); }

  @media (max-width: 680px) {
    .notepad-stack { padding: 5px; border-radius: 9px 14px 11px 9px; }
    .notepad-paper { padding: 0 14px 28px 48px; min-height: calc(100svh - 128px); }
    .notepad-paper::before { left: 7px; top: 28px; bottom: 28px; }
    .notepad-lines { min-height: calc(100svh - 170px); }
    .notepad-tabs { right: 12px; gap: 5px; }
    .np-tab { height: 35px; padding: 2px 10px 0; font-size: 13px; }
    .np-tab.active { height: 42px; }
    .notepad-head { padding-right: 0; height: 76px; gap: 8px; align-items: flex-end; }
    .np-date { font-size: clamp(16px, 5vw, 21px); }
    .np-count { font-size: 9px; }
    .np-add { gap: 6px; }
    .np-add input { font-size: 15px; }
    .np-add-qty { width: 74px; }
    .np-hint { font-size: 11px; }
    .np-exit { right: 10px; bottom: 10px; }
  }
</style>
