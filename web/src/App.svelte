<script>
  import Tasks from './views/Tasks.svelte'
  import Notepad from './views/Notepad.svelte'
  import Shopping from './views/Shopping.svelte'
  import Members from './views/Members.svelte'
  import Analytics from './views/Analytics.svelte'
  import Audit from './views/Audit.svelte'
  import Settings from './views/Settings.svelte'
  import { api, getMember, setMember } from './api.js'

  let view = $state('notepad')
  const views = {
    notepad: { label: 'Notitieblok', component: Notepad },
    tasks: { label: 'Taken', component: Tasks },
    shopping: { label: 'Boodschappen', component: Shopping },
    members: { label: 'Huisgenoten', component: Members },
    analytics: { label: 'Analyse', component: Analytics },
    audit: { label: 'Logboek', component: Audit },
    settings: { label: 'Instellingen', component: Settings }
  }

  let members = $state([])
  let currentMember = $state(getMember())
  let error = $state('')

  async function loadMembers() {
    try {
      members = await api.get('/api/v1/members')
      if (currentMember) {
        const still = members.find((m) => m.id === currentMember.id)
        if (still) currentMember = still
        else {
          currentMember = null
          setMember(null)
        }
      }
    } catch (e) {
      error = e.message
    }
  }
  loadMembers()

  function pickMember(e) {
    const m = members.find((x) => x.id === Number(e.target.value))
    currentMember = m || null
    setMember(currentMember)
  }

  function refreshMembers() {
    loadMembers()
  }
</script>

<div class="app" class:wide={view === 'notepad'}>
  {#if view !== 'notepad'}
    <header class="topbar">
      <div class="logo">🏡 Huistaak<span>.</span></div>
      <div class="member-picker">
        <span class="muted">Ik ben:</span>
        <select onchange={pickMember} value={currentMember ? currentMember.id : ''}>
          <option value="">— kies —</option>
          {#each members as m (m.id)}
            <option value={m.id}>{m.name}</option>
          {/each}
        </select>
        {#if currentMember}
          <span class="dot" style="background:{currentMember.color || 'var(--accent)'}"></span>
        {/if}
      </div>
    </header>

    <nav class="tabs">
      {#each Object.entries(views) as [key, v] (key)}
        <button class:active={view === key} onclick={() => (view = key)}>{v.label}</button>
      {/each}
    </nav>

    <div style="height: 14px"></div>
  {/if}

  {#if error}
    <div class="error-banner">{error} — controleer Instellingen (server-URL / token), of start de backend.</div>
  {/if}

  {#key view}
    {@const C = views[view].component}
    <C {members} {currentMember} onrefresh={refreshMembers} onexit={() => (view = 'taken')} />
  {/key}

  {#if view !== 'notepad'}
    <p class="footer-note">Huistaak — huistaken &amp; boodschappenlijst</p>
  {/if}
</div>
