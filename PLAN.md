# Huistaak — Household Task & Shopping List App

Self-hosted app to manage recurring/single household tasks and a shared shopping
list, with member attribution, analytics, a web frontend, and a Home Assistant
(HACS) integration. Small footprint, runs in Docker.

## Stack
- **Backend:** Go 1.22+, single static binary (CGO disabled), serves REST API + embedded frontend.
- **DB:** SQLite via `modernc.org/sqlite` (pure Go, no CGO) → scratch-compatible Docker image.
- **Frontend:** Svelte (Vite SPA), embedded with `go:embed`.
- **Home Assistant:** Python HACS custom component, two-way sync via native `todo` entities.
- **Deploy:** multi-stage Dockerfile → ~25 MB distroless/scratch image + `docker-compose.yml`.

## Defaults
- **Port:** `3552` (overridable via `HUISTAAK_PORT`).
- **DB file:** `/data/huistaak.db` (named volume).
- **Auth:** shared household token via `HUISTAAK_TOKEN`, sent as `Authorization: Bearer <token>`.

## Repository layout (as built)
    huistaak/
    ├── cmd/huistaak/main.go
    ├── internal/
    │   ├── api/          # HTTP handlers, router, auth middleware
    │   ├── store/        # SQLite access + migrations
    │   ├── model/        # structs/types
    │   ├── recurrence/   # interval + cron scheduling math (pure functions)
    │   ├── scheduler/    # background ticker for calendar recurrences
    │   └── config/       # env/config loading
    ├── web/              # Svelte SPA (Vite); web/dist embedded via web/embed.go
    ├── custom_components/huistaak/   # Home Assistant integration (HACS path)
    ├── Dockerfile
    ├── docker-compose.yml
    ├── go.mod
    └── README.md

Status: implemented and tested (go test ./... green, frontend builds,
~38 KB gzipped SPA, API smoke-tested end-to-end, Docker image builds and
runs). Additional features since first build: HA user → member linking
(options flow, context-based attribution), full audit log with
`/api/v1/audit` endpoint and an Audit view, auto-assignment strategies
(manual/rotate/random/least), a skeuomorphic Dutch "Notitieblok" page with
drawable checkmarks & strike-throughs (perfect-freehand, Kalam font, marks
persisted per completion), humanized Dutch due dates, and completer
attribution on the notepad.

## Data model
- **members** — `id`, `name`, `color`, `created_at`. Simple shared household (no passwords).
- **tasks** — definition: `id`, `title`, `description`, `type` (`single`|`recurring`),
  `recurrence_type` (`interval`|`calendar`), `interval_value`, `interval_unit`
  (hours/days/weeks/months), `cron` (5-field, optional), `assignee_id` (optional),
  `active`, `created_by`, `created_at`.
- **task_instances** — concrete occurrences: `id`, `task_id`, `due_at`, `status`
  (`pending`|`done`), `completed_at`, `completed_by`, `created_at`. Single tasks = one
  instance; recurring tasks spawn the next instance on completion (interval) or schedule (calendar).
- **shopping_items** — `id`, `name`, `quantity`, `category`, `store`, `checked`,
  `checked_at`, `checked_by`, `created_by`, `created_at`, `position`.

Completion history is retained (never deleted) to power analytics and "who did what".

## Recurrence logic
- **Interval mode:** on check-off compute `next_due = completed_at + interval`, create next instance.
- **Calendar mode:** 5-field cron (`min hour dom month dow`) defines cadence; a background
  ticker (~every 15 min) materializes upcoming instances and computes overdue. Completing
  early does not shift the calendar.
- **Overdue** derived from `due_at < now` (computed on read + ticker); no extra state.

## API surface (JSON, `/api/v1`)
- Members: `GET/POST/PATCH/DELETE /members`
- Tasks: `GET/POST/PATCH/DELETE /tasks`; `GET /tasks/:id/instances`
- Instances: `POST /instances/:id/complete` (body `member_id`), `POST /instances/:id/reopen`
- Shopping: `GET/POST/PATCH/DELETE /shopping`; `POST /shopping/:id/check`
- Analytics: `GET /analytics/summary`, `/analytics/leaderboard`, `/analytics/activity`, `/analytics/overdue`
- `GET /healthz`

## Home Assistant component
- `custom_components/huistaak/` — config flow (URL + token) + `coordinator` polling the API.
- Exposes:
  - `todo` entities for **Tasks** and **Shopping list** (native Lovelace to-do UI; two-way sync:
    HA service calls → API writes, API changes → coordinator refresh).
  - `sensor` entities: overdue count, upcoming task count, shopping items remaining,
    per-member completion counts.
  - `button`/service for "complete task" by member.
- Distributed as a HACS integration; setup documented in README.

## Analytics module
SQL aggregations over completion history: per-member completion counts (leaderboard),
tasks done over time (heatmap/trend), streaks, overdue trends, shopping items added/checked.
Rendered in the Svelte Analytics view with uPlot (small bundle).

## Frontend views
- **Tasks** (filters: today / upcoming / overdue / all; check-off with "who did it" picker)
- **Shopping list** (add with name/quantity/category/store, check off)
- **Members** (manage household)
- **Analytics** (charts + leaderboard)
- **Settings** (API token, recurrence defaults)

## Docker
- `Dockerfile`: stage 1 builds Svelte → static; stage 2 builds Go binary (embedding web
  assets); stage 3 copies binary onto `gcr.io/distroless/static` (or scratch).
- `docker-compose.yml`: named volume for `/data`, env for `HUISTAAK_TOKEN`, `HUISTAAK_PORT`, `TZ`.

## Build order (milestones)
1. Go skeleton + config + SQLite store + migrations.
2. Task/shopping REST API + recurrence scheduler.
3. Analytics endpoints + tests.
4. Svelte frontend (tasks + shopping + members + analytics).
5. Docker multi-stage build + compose.
6. Home Assistant HACS component (todo entities, sensors, two-way sync).
7. README + HA setup docs.

## Testing
- Go: `go test ./...` — store, scheduler (recurrence edge cases), API handlers
  (httptest + in-memory SQLite).
- Frontend: Vitest for core logic; `vite build` for type checking.
