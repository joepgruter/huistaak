<script>
  import { getStroke } from 'perfect-freehand'

  let { item, done = false, oncomplete } = $props()

  const BOX = 28

  // An item is done either because it came from the "done today" snapshot
  // (done=true) or because it was completed in-place during this session.
  let isDone = $derived(done || item.status === 'done')
  let interactive = $derived(!isDone && !!oncomplete)

  let boxW = $state(BOX)
  let boxH = $state(BOX)
  let textW = $state(0)
  let textH = $state(0)

  // active gesture
  let activeId = null
  let target = '' // 'box' | 'text'
  let gestureW = 1
  let gestureH = 1
  let startX = 0
  let startY = 0
  let moved = false
  let draft = $state(null) // { target, points: [[x, y, p]] } in px

  // Predefined handwritten check for taps / non-touch clicks.
  const DEFAULT_CHECK = [
    [0.16, 0.52, 0.35], [0.3, 0.78, 0.65], [0.46, 0.52, 0.85],
    [0.62, 0.3, 0.9], [0.84, 0.08, 0.5]
  ]

  function defaultStrike(n = 22) {
    const pts = []
    for (let i = 0; i <= n; i++) {
      const t = i / n
      pts.push([
        0.02 + t * 0.96,
        0.5 + Math.sin(t * Math.PI * 2.3) * 0.07,
        0.55 + Math.sin(t * Math.PI) * 0.3
      ])
    }
    return pts
  }

  const clamp01 = (v) => Math.min(1, Math.max(0, v))

  const avg = (a, b) => (a + b) / 2
  function strokePath(pts, size) {
    const stroke = getStroke(pts, {
      size,
      thinning: 0.6,
      smoothing: 0.6,
      streamline: 0.4,
      last: true
    })
    if (stroke.length < 4) return ''
    let d = `M${stroke[0][0].toFixed(2)},${stroke[0][1].toFixed(2)}`
    for (let i = 0; i < stroke.length; i++) {
      const [x0, y0] = stroke[i]
      const [x1, y1] = stroke[(i + 1) % stroke.length]
      d += ` Q${x0.toFixed(2)},${y0.toFixed(2)} ${avg(x0, x1).toFixed(2)},${avg(y0, y1).toFixed(2)}`
    }
    return d + 'Z'
  }

  // saved mark (normalized 0..1) -> pixel points for this element
  function savedPoints(kind) {
    const src = item.mark_points?.length ? item.mark_points : (kind === 'check' ? DEFAULT_CHECK : defaultStrike())
    const [w, h] = kind === 'check' ? [boxW, boxH] : [textW, textH]
    if (!w || !h) return []
    return src.map(([x, y, p]) => [x * w, y * h, p ?? 0.5])
  }

  function down(e, t) {
    if (!interactive || activeId !== null) return
    activeId = e.pointerId
    e.currentTarget.setPointerCapture?.(e.pointerId)
    const rect = e.currentTarget.getBoundingClientRect()
    target = t
    gestureW = rect.width || 1
    gestureH = rect.height || 1
    startX = e.clientX - rect.left
    startY = e.clientY - rect.top
    moved = false
    draft = { target: t, points: [[startX, startY, e.pressure || 0.5]] }
  }

  function move(e) {
    if (activeId === null || e.pointerId !== activeId || !draft) return
    const rect = e.currentTarget.getBoundingClientRect()
    const x = e.clientX - rect.left
    const y = e.clientY - rect.top
    if (!moved && Math.hypot(x - startX, y - startY) > 7) moved = true
    draft.points.push([x, y, e.pressure || 0.5])
  }

  function up(e) {
    if (activeId === null || e.pointerId !== activeId) return
    activeId = null
    const d = draft
    draft = null
    if (!d || !oncomplete) return
    if (!moved) {
      // tap / click: use the natural handwritten default shape
      oncomplete(item, {
        kind: d.target === 'box' ? 'check' : 'strike',
        points: d.target === 'box' ? DEFAULT_CHECK : defaultStrike()
      })
      return
    }
    const pts = d.points.map(([x, y, p]) => [clamp01(x / gestureW), clamp01(y / gestureH), p])
    oncomplete(item, { kind: d.target === 'box' ? 'check' : 'strike', points: pts })
  }

  function cancel(e) {
    if (e.pointerId !== activeId) return
    activeId = null
    draft = null
  }

  function key(e, t) {
    if (!interactive || (e.key !== 'Enter' && e.key !== ' ')) return
    e.preventDefault()
    oncomplete?.(item, t === 'box' ? { kind: 'check', points: DEFAULT_CHECK } : { kind: 'strike', points: defaultStrike() })
  }

  const fmtDueShort = (iso) => {
    const d = new Date(iso)
    const n = new Date()
    const today = new Date(n.getFullYear(), n.getMonth(), n.getDate())
    const due = new Date(d.getFullYear(), d.getMonth(), d.getDate())
    const diff = Math.round((due - today) / 86400000)
    if (diff === 0) return 'vandaag'
    if (diff === 1) return 'morgen'
    if (diff === -1) return 'gisteren'
    if (diff < 0) return Math.abs(diff) + ' dagen te laat'
    if (diff <= 7) return 'over ' + diff + ' dagen'
    return d.toLocaleDateString('nl-NL', { weekday: 'short', day: 'numeric', month: 'short' })
  }
</script>

<div class="note-row" class:is-done={isDone}>
  <!-- the [ ] box: draw a check inside, or tap/click -->
  <svg
    class="note-box"
    viewBox="0 0 {boxW || BOX} {boxH || BOX}"
    bind:clientWidth={boxW}
    bind:clientHeight={boxH}
    role={interactive ? 'button' : undefined}
    tabindex={interactive ? 0 : undefined}
    aria-label={interactive ? `Complete ${item.task_title} with a checkmark` : undefined}
    onkeydown={interactive ? (e) => key(e, 'box') : undefined}
    onpointerdown={interactive ? (e) => down(e, 'box') : undefined}
    onpointermove={interactive ? move : undefined}
    onpointerup={interactive ? up : undefined}
    onpointercancel={interactive ? cancel : undefined}
  >
    <rect class="box-frame" x="2.5" y="2.5" width="{(boxW || BOX) - 5}" height="{(boxH || BOX) - 5}" rx="3" />
    {#if isDone && (item.mark_kind === 'check' || !item.mark_kind)}
      <path class="ink" d={strokePath(savedPoints('check'), 3.4)} />
    {/if}
    {#if draft?.target === 'box'}
      <path class="ink" d={strokePath(draft.points, 3.4)} />
    {/if}
  </svg>

  <!-- the task text: drag across to strike, or click -->
  <div
    class="note-text"
    role={interactive ? 'button' : undefined}
    tabindex={interactive ? 0 : undefined}
    aria-label={interactive ? `Strike through ${item.task_title}` : undefined}
    onkeydown={interactive ? (e) => key(e, 'text') : undefined}
    bind:clientWidth={textW}
    bind:clientHeight={textH}
    onpointerdown={interactive ? (e) => down(e, 'text') : undefined}
    onpointermove={interactive ? move : undefined}
    onpointerup={interactive ? up : undefined}
    onpointercancel={interactive ? cancel : undefined}
  >
    <span class="note-title">{item.task_title}</span>
    {#if item.assignee}
      <span class="note-meta">→ {item.assignee.name}</span>
    {/if}
    {#if isDone}
      {#if item.completed_by_member}
        <span class="note-meta">door {item.completed_by_member.name}</span>
      {/if}
    {:else}
      <span class="note-meta">{fmtDueShort(item.due_at)}</span>
    {/if}
    {#if isDone && (item.mark_kind === 'strike' || !item.mark_kind)}
      <svg class="note-strike" viewBox="0 0 {textW || 1} {textH || 1}">
        <path class="ink" d={strokePath(savedPoints('strike'), 3.4)} />
      </svg>
    {/if}
    {#if draft?.target === 'text'}
      <svg class="note-strike" viewBox="0 0 {textW || 1} {textH || 1}">
        <path class="ink" d={strokePath(draft.points, 3.4)} />
      </svg>
    {/if}
  </div>
</div>

<style>
  .note-row {
    display: flex;
    align-items: flex-end;
    gap: 12px;
    height: var(--rule, 34px);
    position: relative;
  }

  .note-box {
    width: 28px;
    height: 28px;
    flex-shrink: 0;
    align-self: flex-end;
    margin-bottom: 3px;
    touch-action: none;
    cursor: pointer;
    overflow: visible;
  }
  .box-frame {
    fill: none;
    stroke: var(--ink, #2b3a67);
    stroke-width: 1.7;
    stroke-linecap: round;
    stroke-linejoin: round;
    opacity: 0.76;
  }
  .ink {
    fill: var(--ink, #2b3a67);
    stroke: none;
    opacity: 0.92;
  }

  .note-text {
    position: relative;
    flex: 1;
    min-width: 0;
    display: flex;
    align-items: baseline;
    gap: 8px;
    height: 100%;
    padding: 0 4px 1px;
    touch-action: pan-y;
    cursor: pointer;
    user-select: none;
    -webkit-user-select: none;
    font-family: 'Kalam', 'Segoe Print', cursive;
    font-size: 19px;
    line-height: 1;
    color: var(--ink, #2b3a67);
    text-shadow: none;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .note-title { position: relative; z-index: 1; }
  .note-meta {
    font-family: 'Helvetica Neue', Helvetica, sans-serif;
    font-size: 11px;
    letter-spacing: 0.01em;
    color: #85877d;
    position: relative;
    z-index: 1;
    flex-shrink: 0;
  }
  .note-strike {
    position: absolute;
    inset: 0;
    width: 100%;
    height: 100%;
    pointer-events: none;
    overflow: visible;
  }

  .note-row.is-done { opacity: 0.62; }
</style>
