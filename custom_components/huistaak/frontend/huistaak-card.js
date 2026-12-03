// Huistaak Lovelace card: open tasks (grouped by due date) and the shopping list.
// Served and registered by the Huistaak integration; no separate install needed.

const esc = (s) =>
  String(s ?? "").replace(/[&<>"']/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" })[c]);

const dueDate = (due) => (due ? new Date(due.length === 10 ? `${due}T00:00:00` : due) : null);

function dueGroup(t, now) {
  const due = t._due;
  if (!due) return "later";
  const startOfToday = new Date(now.getFullYear(), now.getMonth(), now.getDate());
  const startOfTomorrow = new Date(startOfToday.getTime() + 86400000);
  const dateOnly = t.due.length === 10;
  if (due < startOfToday || (!dateOnly && due < now)) return "overdue";
  return due < startOfTomorrow ? "today" : "later";
}

function dueLabel(due, now) {
  if (!due) return "";
  const days = Math.round(
    (new Date(due.getFullYear(), due.getMonth(), due.getDate()) -
      new Date(now.getFullYear(), now.getMonth(), now.getDate())) / 86400000
  );
  const time = due.getHours() || due.getMinutes()
    ? ` ${due.toLocaleTimeString("nl-NL", { hour: "2-digit", minute: "2-digit" })}`
    : "";
  if (days === 0) return `vandaag${time}`;
  if (days === 1) return `morgen${time}`;
  if (days === -1) return `gisteren${time}`;
  if (days < 0) return `${-days} dagen geleden`;
  if (days < 7) return due.toLocaleDateString("nl-NL", { weekday: "long" }) + time;
  return due.toLocaleDateString("nl-NL", { day: "numeric", month: "short" });
}

const GROUPS = [
  ["overdue", "Te laat"],
  ["today", "Vandaag"],
  ["later", "Binnenkort"],
];

class HuistaakCard extends HTMLElement {
  setConfig(config) {
    this._config = {
      title: "Huistaak",
      tasks_entity: "todo.huistaak_tasks",
      shopping_entity: "todo.huistaak_shopping_list",
      show_shopping: true,
      ...config,
    };
    this._items = {};
    this._resubscribe();
  }

  set hass(hass) {
    const first = !this._hass;
    this._hass = hass;
    if (first) this._resubscribe();
  }

  connectedCallback() {
    this._resubscribe();
  }

  disconnectedCallback() {
    this._unsubscribe();
  }

  getCardSize() {
    return 2 + (this._items.tasks?.length || 0) + (this._items.shopping?.length || 0);
  }

  static getStubConfig(hass) {
    const ids = Object.keys(hass.states).filter(
      (id) => id.startsWith("todo.") && hass.entities?.[id]?.platform === "huistaak"
    );
    // Explicit defaults so the visual editor shows what the card renders.
    const config = { title: "Huistaak", show_shopping: true };
    const tasks = ids.find((id) => id.includes("task"));
    const shopping = ids.find((id) => id.includes("shopping"));
    if (tasks) config.tasks_entity = tasks;
    if (shopping) config.shopping_entity = shopping;
    return config;
  }

  // Home Assistant renders this schema as the card's visual editor.
  static getConfigForm() {
    const todo = { entity: { domain: "todo", integration: "huistaak" } };
    const labels = {
      title: "Titel",
      tasks_entity: "Takenlijst",
      shopping_entity: "Boodschappenlijst",
      show_shopping: "Boodschappen tonen",
    };
    return {
      schema: [
        { name: "title", selector: { text: {} } },
        { name: "tasks_entity", required: true, selector: todo },
        { name: "show_shopping", selector: { boolean: {} } },
        { name: "shopping_entity", selector: todo },
      ],
      computeLabel: (s) => labels[s.name],
    };
  }

  _entities() {
    const c = this._config;
    const out = { tasks: c.tasks_entity };
    if (c.show_shopping) out.shopping = c.shopping_entity;
    return out;
  }

  _unsubscribe() {
    (this._unsubs || []).forEach((p) => p.then((unsub) => unsub()).catch(() => {}));
    this._unsubs = [];
  }

  _resubscribe() {
    this._unsubscribe();
    if (!this._hass || !this._config || !this.isConnected) return;
    this._unsubs = Object.entries(this._entities()).map(([kind, entity_id]) =>
      this._hass.connection
        .subscribeMessage(
          (msg) => {
            this._items[kind] = msg.items || [];
            this._error = null; // data arrived, so any earlier failure is over
            this._render();
          },
          { type: "todo/item/subscribe", entity_id }
        )
        .catch((err) => {
          this._items[kind] = null;
          this._error = `${entity_id}: ${err.message || err.code || err}`;
          this._render();
        })
    );
    this._render();
  }

  _call(service, entity_id, data) {
    return this._hass
      .callService("todo", service, data, { entity_id })
      .catch((err) => {
        this._error = err.message || String(err);
        this._render();
      });
  }

  _render() {
    if (!this._config) return;
    if (!this.shadowRoot) {
      this.attachShadow({ mode: "open" });
      this.shadowRoot.addEventListener("change", (e) => this._onChange(e));
      this.shadowRoot.addEventListener("submit", (e) => this._onSubmit(e));
      this.shadowRoot.addEventListener("click", (e) => this._onClick(e));
    }
    const now = new Date();
    const c = this._config;
    const tasks = this._items.tasks;

    let tasksHtml = '<div class="empty">Laden…</div>';
    if (tasks) {
      const groups = { overdue: [], today: [], later: [] };
      tasks
        .filter((t) => t.status === "needs_action")
        .map((t) => ({ ...t, _due: dueDate(t.due) }))
        .sort((a, b) => (a._due?.getTime() ?? Infinity) - (b._due?.getTime() ?? Infinity))
        .forEach((t) => groups[dueGroup(t, now)].push(t));
      tasksHtml = tasks.length
        ? GROUPS.filter(([key]) => groups[key].length)
            .map(
              ([key, label]) => `
              <div class="group ${key}">${label} <span>${groups[key].length}</span></div>
              ${groups[key].map((t) => this._row("tasks", t, dueLabel(t._due, now), key)).join("")}`
            )
            .join("")
        : '<div class="empty">Alles gedaan 🎉</div>';
    }

    let shoppingHtml = "";
    if (c.show_shopping) {
      const shopping = this._items.shopping;
      const open = (shopping || []).filter((s) => s.status === "needs_action");
      const done = (shopping || []).filter((s) => s.status === "completed");
      shoppingHtml = `
        <div class="section">Boodschappen <span>${open.length}</span></div>
        <form data-kind="shopping"><input name="summary" placeholder="Item toevoegen…" autocomplete="off"></form>
        ${open.map((s) => this._row("shopping", s, s.description)).join("")}
        ${done.map((s) => this._row("shopping", s, s.description, "done")).join("")}
        ${done.length ? `<button class="clear" data-kind="shopping">${done.length} afgevinkt wissen</button>` : ""}`;
    }

    const oldInput = this.shadowRoot.querySelector("form input");
    const typed = oldInput?.value || "";
    const focused = oldInput && this.shadowRoot.activeElement === oldInput;

    this.shadowRoot.innerHTML = `
      <style>
        .content { padding: 0 16px 16px; }
        .section { font-weight: 500; margin: 16px 0 4px; font-size: 1.1em; }
        .section span, .group span { opacity: .6; font-weight: normal; }
        .group { margin: 12px 0 2px; font-size: .85em; text-transform: uppercase; letter-spacing: .05em; color: var(--secondary-text-color); }
        .group.overdue { color: var(--error-color, #db4437); }
        label { display: flex; align-items: center; gap: 12px; padding: 6px 0; cursor: pointer; }
        input[type=checkbox] { width: 20px; height: 20px; flex: none; accent-color: var(--primary-color); cursor: pointer; }
        .text { flex: 1; min-width: 0; }
        .sub { font-size: .85em; color: var(--secondary-text-color); }
        .overdue .sub { color: var(--error-color, #db4437); }
        .done .text { text-decoration: line-through; opacity: .5; }
        .empty { padding: 8px 0; color: var(--secondary-text-color); }
        .error { color: var(--error-color, #db4437); font-size: .85em; padding: 4px 0; }
        form { margin: 4px 0; }
        form input { width: 100%; box-sizing: border-box; padding: 8px; border-radius: 6px; border: 1px solid var(--divider-color); background: var(--card-background-color); color: var(--primary-text-color); font: inherit; }
        .clear { margin-top: 4px; background: none; border: none; color: var(--primary-color); cursor: pointer; padding: 4px 0; font: inherit; }
      </style>
      <ha-card header="${esc(c.title)}">
        <div class="content">
          ${this._error ? `<div class="error">${esc(this._error)}</div>` : ""}
          ${c.show_shopping ? '<div class="section">Taken</div>' : ""}
          ${tasksHtml}
          ${shoppingHtml}
        </div>
      </ha-card>`;

    const newInput = this.shadowRoot.querySelector("form input");
    if (newInput) {
      newInput.value = typed;
      if (focused) newInput.focus();
    }
  }

  _row(kind, item, sub, cls = "") {
    const checked = item.status === "completed";
    return `
      <label class="${cls}">
        <input type="checkbox" data-kind="${kind}" data-uid="${esc(item.uid)}" ${checked ? "checked" : ""}>
        <div class="text">${esc(item.summary)}${sub ? `<div class="sub">${esc(sub)}</div>` : ""}</div>
      </label>`;
  }

  _onChange(e) {
    const el = e.target;
    if (el.type !== "checkbox") return;
    this._error = null;
    this._call("update_item", this._entities()[el.dataset.kind], {
      item: el.dataset.uid,
      status: el.checked ? "completed" : "needs_action",
    });
  }

  _onSubmit(e) {
    e.preventDefault();
    // Not elements.item: that is the collection's item() method, not the field.
    const input = e.target.elements.summary;
    const text = input.value.trim();
    if (!text) return;
    input.value = "";
    this._error = null;
    this._call("add_item", this._entities()[e.target.dataset.kind], { item: text });
  }

  _onClick(e) {
    if (!e.target.classList.contains("clear")) return;
    this._error = null;
    this._call("remove_completed_items", this._entities()[e.target.dataset.kind], {});
  }
}

if (!customElements.get("huistaak-card")) {
  customElements.define("huistaak-card", HuistaakCard);
  window.customCards = window.customCards || [];
  window.customCards.push({
    type: "huistaak-card",
    name: "Huistaak",
    description: "Huishoudtaken op deadline, plus de boodschappenlijst.",
    preview: false,
  });
}
