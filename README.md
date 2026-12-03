# Huistaak 🏡

Self-hosted household task scheduler and shopping list. Track chores that
recur (interval-based or calendar/cron-based) and single one-off tasks, check
them off as members of your house, see **who did what**, and get analytics.
Manage everything from the built-in web UI, the REST API, or Home Assistant.

## Features

- **Tasks** — single or repeating. Repeating tasks use either an *interval*
  ("every 7 days after completion"; next due date is scheduled when checked
  off) or a *calendar* schedule (5-field cron, e.g. `0 9 * * 1` = every Monday
  09:00).
- **Assignment** — each occurrence is assigned when it is scheduled: manually
  (fixed member or anyone), or automatically via *next in line* (rotation
  through all members), *random*, or *least done* (member with the fewest
  completions of that task). Anyone can still complete a task — the who-did-it
  picker records the actual completer.
- **Attribution** — every completion records who did it.
- **Shopping list** — items with name, quantity, category and store.
- **Notepad** — a fullscreen skeuomorphic paper page: tasks in handwriting
  (Kalam font, self-hosted) on ruled paper, aligned to the lines. Draw a
  checkmark in the `[ ]` box or drag across a task to strike it off (taps/
  clicks use a natural handwritten shape); the drawn marks are saved and
  replayed, together with who completed the task. Completed items stay in
  place — nothing jumps around — and newly scheduled occurrences only appear
  after a refresh. A "don't ask this session" option in the who-did-it popup
  lets you strike everything off in one go.
- **Dutch UI** — the whole interface is in Dutch; due dates are humanized
  ("vandaag om 09:00", "morgen", "over 3 dagen", "3 dagen overtijd").
- **Analytics** — leaderboard, completions per day, overdue trends and
  on-time performance per task.
- **Audit log** — every change (members, tasks, occurrences, shopping) is
  recorded with who made it (web session, Home Assistant user link, or
  system/scheduler), when, and what changed. Browsable in the UI and
  available via the API.
- **Home Assistant integration** — native to-do lists for tasks and shopping,
  summary sensors and services, two-way sync.
- **Small footprint** — single ~20 MB Go binary with the frontend embedded,
  SQLite storage, ~25 MB distroless Docker image, no external dependencies.

## Quick start (Docker)

```bash
docker compose up -d
```

Set a shared API token in `.env` or your environment (recommended, and required
for Home Assistant):

```bash
export HUISTAAK_TOKEN=$(openssl rand -hex 16)
docker compose up -d
```

Open `http://localhost:3552`. On first use: add your household members under
**Members**, pick who you are in the top bar, and start adding tasks.

Data is stored in a named volume at `/data/huistaak.db`.

<details>
<summary>Troubleshooting: <code>unable to open database file</code></summary>

The container runs as uid 65532. The image ships `/data` with the right
ownership, and a fresh *named* volume inherits it. If you bind-mount a host
directory instead, make it writable for that uid:

```bash
sudo chown -R 65532:65532 ./huistaak-data
```

or run the container as your own user by adding `user: "1000:1000"` to the
compose service.

</details>

## Configuration

| Env var          | Default                  | Description                              |
| ---------------- | ------------------------ | ---------------------------------------- |
| `HUISTAAK_PORT`  | `3552`                   | HTTP port                                |
| `HUISTAAK_DB`    | `/data/huistaak.db`      | SQLite database path                     |
| `HUISTAAK_TOKEN` | *(empty)*                | Shared API token; empty disables auth    |
| `TZ`             | —                        | Timezone for the container               |

Auth model: one shared household token (`Authorization: Bearer <token>`) —
no per-user accounts. Members are identified by name and selected when
completing tasks.

## Home Assistant integration

1. Copy `custom_components/huistaak` into your Home Assistant `config/custom_components/` directory and restart HA
   (or add this repo as a HACS *custom repository* of type **Integration**).
2. In HA: **Settings → Devices & Services → Add Integration → Huistaak**.
3. Enter your Huistaak URL (e.g. `http://<host>:3552`), the API token, and
   optionally a *default member name* — used to attribute completions made
   from Home Assistant.

You get:

- **To-do lists** — `todo.huistaak_tasks` and `todo.huistaak_shopping_list`,
  usable from the Lovelace to-do card. Checking items off syncs back to
  Huistaak; changes in Huistaak show up in HA automatically.
- **Dashboard card** — `custom:huistaak-card`, loaded automatically by the
  integration (no separate resource needed). Edit a dashboard → Add card →
  search "Huistaak". Shows open tasks grouped Overdue / Today / Upcoming with
  assignee and due time, plus the shopping list with an add box. Options:

  ```yaml
  type: custom:huistaak-card
  title: Huistaak                              # optional
  tasks_entity: todo.huistaak_tasks            # optional
  shopping_entity: todo.huistaak_shopping_list # optional
  show_shopping: true                          # optional
  ```
- **Sensors** — overdue tasks, open tasks, completed last 7 days, shopping
  to buy.
- **Services**
  - `huistaak.complete_task` — `instance_id`, optional `member_id`.
  - `huistaak.add_shopping_item` — `name`, optional `quantity`, `category`,
    `store`.

### Linking Home Assistant users to members

Open the integration's **Configure** dialog (Settings → Devices & Services →
Huistaak → Configure). For each Home Assistant user, pick the Huistaak member
they are. Actions then attribute automatically:

- Checking off a task or shopping item from the to-do card is attributed to
  the member linked to the acting HA user.
- `huistaak.complete_task` / `huistaak.add_shopping_item` called by an
  automation or script use the configured **default member**; an explicit
  `member_id` in the service data always wins.
- Mappings of deleted members are ignored until re-configured.

Example automation:

```yaml
automation:
  - alias: "Add milk when it runs low"
    trigger: ...
    action:
      - service: huistaak.add_shopping_item
        data: { name: "Milk", quantity: "2 L", store: "Albert Heijn" }
```

## API

All endpoints live under `/api/v1` and speak JSON. With `HUISTAAK_TOKEN` set,
send `Authorization: Bearer <token>`.

| Method | Path                            | Description                     |
| ------ | ------------------------------- | ------------------------------- |
| GET    | `/healthz`                      | Health check                    |
| GET/POST | `/members`                    | List / add members              |
| PATCH/DELETE | `/members/{id}`           | Update / delete member          |
| GET/POST | `/tasks`                      | List (with next instance) / add |
| GET/PATCH/DELETE | `/tasks/{id}`         | Get / update / delete task      |
| GET    | `/tasks/{id}/instances`         | History of occurrences          |
| POST   | `/tasks/{id}/complete`          | Complete the pending instance   |
| GET    | `/instances/open`               | All pending/overdue instances   |
| GET    | `/notepad`                      | Notepad view data (open + done-today) |
| POST   | `/instances/{id}/complete`      | Complete (body `member_id`, optional `mark: {kind, points}`) |
| POST   | `/instances/{id}/reopen`        | Undo a completion               |
| GET/POST | `/shopping`                   | List (`?include_checked=...`) / add |
| PATCH/DELETE | `/shopping/{id}`          | Edit / delete item              |
| POST   | `/shopping/{id}/check`          | Check off / uncheck             |
| POST   | `/shopping/clear-checked`       | Remove all checked items        |
| GET    | `/analytics/summary`            | Totals and counters             |
| GET    | `/analytics/leaderboard?days=`  | Completions per member          |
| GET    | `/analytics/activity?days=`     | Completions per day (+by member)|
| GET    | `/analytics/overdue`            | Overdue items + on-time stats   |
| GET    | `/audit`                        | Audit log (`limit`, `offset`, `entity_type`, `member_id`) |

Change attribution: clients may send `X-Huistaak-Member` (the acting member's
ID) and `X-Huistaak-Source` (e.g. `web`, `home-assistant`) headers on any
request; mutations are then recorded in the audit log with that attribution.
The web UI and the HA integration do this automatically — HA sends the member
resolved from the linked Home Assistant user.

Example:

```bash
curl -H "Authorization: Bearer $HUISTAAK_TOKEN" \
  localhost:3552/api/v1/tasks -d '{
    "title": "Water the plants",
    "type": "recurring",
    "recurrence_type": "calendar",
    "cron": "0 9 * * 1,4",
    "assign_mode": "rotate"
  }'
```

`assign_mode` is one of `manual` (uses `assignee_id`, may be null for
"anyone"), `rotate`, `random` or `least`. Auto-assigned occurrences carry
their own `assignee_id` on the instance.

## Development

```bash
# Backend
go test ./...
go run ./cmd/huistaak            # serves API + built frontend on :3552

# Frontend (hot reload with proxy to the backend)
cd web && npm install && npm run dev
```

### Build and push to GitHub Container Registry

For the normal release flow, use the **Create Release** workflow in the
repository's Actions tab. Choose `patch`, `minor`, or `major`; it creates the
next SemVer release with generated notes and publishes the versioned and
`latest` images to GHCR.

The workflow uses GitHub's built-in `GITHUB_TOKEN` with `packages: write`, so no
additional registry secret is required.

Authenticate with GitHub CLI or provide a GitHub token with package write access:

```bash
gh auth login
./scripts/build-and-push.sh
```

The script pushes `ghcr.io/joepgruter/huistaak:latest` and a tag matching the
current Git commit. Override the image with `GHCR_IMAGE` or provide credentials
with `GHCR_USERNAME` and `GHCR_TOKEN`.

The frontend (`web/`) is a Svelte 5 SPA embedded into the binary with
`go:embed`; `go build` after `npm run build` picks it up.

## Layout

```
cmd/huistaak/          entry point
internal/api/          HTTP handlers, auth middleware
internal/store/        SQLite access (pure-Go driver, no CGO)
internal/recurrence/   interval + cron scheduling math
internal/scheduler/    background ticker for calendar recurrences
web/                   Svelte frontend (built into web/dist, embedded)
custom_components/     Home Assistant integration (HACS-compatible)
Dockerfile             3-stage build → distroless image
docker-compose.yml
```
