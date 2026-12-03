<script>
  import { api, getToken, setToken, getMember, setMember } from '../api.js'

  let { members = [], currentMember = null } = $props()

  let token = $state(getToken())
  let saved = $state(false)
  let error = $state('')

  async function test() {
    error = ''
    saved = false
    try {
      await api.get('/healthz')
      saved = true
    } catch (e) {
      error = 'Could not reach the API: ' + e.message
    }
  }

  function save() {
    setToken(token)
    saved = true
  }

  function clearMember() {
    setMember(null)
    window.location.reload()
  }
</script>

<div class="card">
  <h2>API token</h2>
  <p class="muted">
    If the server runs with <code>HUISTAAK_TOKEN</code> set, requests need that token.
    Leave empty when the server runs without auth.
  </p>
  <form class="inline" onsubmit={(e) => { e.preventDefault(); save() }}>
    <input class="grow" placeholder="API token (optional)" bind:value={token} />
    <button class="btn primary" type="submit">Opslaan</button>
    <button class="btn" type="button" onclick={test}>Test connection</button>
  </form>
  {#if saved && !error}<p class="muted">✓ Token saved.</p>{/if}
  {#if error}<p class="muted" style="color: var(--danger)">{error}</p>{/if}
</div>

<div class="card">
  <h2>Your identity</h2>
  <p class="muted">
    Pick who you are in the header so completions are attributed to you.
    {currentMember ? `Currently: ${currentMember.name}.` : 'No member selected yet.'}
  </p>
  <button class="btn" onclick={clearMember}>Reset identity selection</button>
</div>

<div class="card">
  <h2>About</h2>
  <p class="muted">
    Huistaak is a self-hosted household task scheduler with a shopping list,
    analytics and a Home Assistant integration. Tasks can be single or repeating
    (interval-based or calendar/cron-based). Completions are recorded with who
    did them.
  </p>
</div>
