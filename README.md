# SaaS Starter (Goravel + Inertia + Svelte)

A multi-tenant SaaS starter kit built on [Goravel](https://goravel.dev) (Go) with
Inertia.js and Svelte 5:

- **Auth** — passwordless magic links (users + admins), 2FA (TOTP + single-use recovery codes)
- **Teams** — one team per user; per-member roles (`admin` / `editor` / `viewer`) set by the owner,
  email + share-link invitations (the owner can invite at most 5 people), member management, ownership rules
- **Team workspace** — dashboard with checklist/activity, and Projects as the example
  team-scoped module (copy it to add your own)
- **Account** — profile, locale (EN/ID), email change, 2FA management, notifications inbox,
  self-service JSON data export and account deletion (GDPR-style, audit rows anonymized)
- **Admin panel** — users (search, suspend, impersonate, CSV/JSON export), system settings,
  activity log, server log viewer, system settings
- **Public REST API** — versioned `/api/v1` with team-scoped Bearer tokens ([docs](./docs/api.md))
- **Platform** — terms & privacy pages with recorded consent, maintenance mode, i18n (EN/ID), dark mode

The full specification lives in [`PRD.md`](./PRD.md) — the route map (§6), schema (§5) and
invariants (§2) are the source of truth for anything not covered here.

## Tech stack

| Layer | Choice |
|---|---|
| Backend | Goravel 1.18 (Go) — routing, GORM ORM, validation, sessions, mail, i18n |
| Frontend | Inertia.js ([gonertia](https://github.com/romsar/gonertia)) + Svelte 5 runes |
| UI kit | shadcn-svelte (vega preset, lucide icons) + Tailwind CSS |
| Database | PostgreSQL (default), MySQL/MariaDB or SQLite — switched via `DB_CONNECTION` |
| Bundler | Vite (client bundle) |

## Prerequisites

- **Go** 1.26+ and **Node** 20+ (npm)
- **Database** — PostgreSQL (default), MySQL or SQLite; switch with `DB_CONNECTION`.
  With Flock's Postgres: `localhost:5432`, user `postgres`
- **SMTP** — any provider; with Flock's mail catcher: `localhost:2525`, mails land as
  `.eml` files under `~/.local/share/flock/mail/default/`
- Optional: **air** (Go hot reload, auto-installed by `./air.sh`), **psql** or **mysql**
  client (test database creation for `./qa.sh`)

## Quick start (development)

```bash
cp .env.example .env
go run . artisan key:generate         # fills APP_KEY (required — encrypts 2FA secrets)
```

Edit `.env` at minimum: `DB_HOST/DB_PORT/DB_DATABASE/DB_USERNAME/DB_PASSWORD`,
`APP_URL=http://localhost:3000` (must include the port — magic links are built from it),
and `MAIL_*` for your SMTP/catcher.

```bash
npm install                           # frontend deps
go mod download                       # backend deps
go run . artisan migrate              # create tables
go run . artisan db:seed              # optional: demo data
```

Run two processes (each in its own terminal):

```bash
npm run dev                           # Vite dev server (HMR) on :3200
go run .                              # app server on :3000 — or ./air.sh for Go hot reload
```

Open <http://localhost:3000> and log in as `demo@saas.test` — the magic link arrives in the
mail catcher. Seeded team: **Acme Inc** (you own it) with Budi (admin), Citra (editor),
Dimas (viewer) and one pending invitation. The admin panel is at
`/admin`; the seeded admin is `admin@saas.test` (create your own with `admin:create`).

## Quick start (Docker)

Runs the production build with PostgreSQL and Mailpit (catches magic-link mails):

```bash
printf 'APP_KEY=%s\n' "$(LC_ALL=C tr -dc 'A-Za-z0-9' </dev/urandom | head -c 32)" > .env.docker
docker compose --env-file .env.docker up -d --build                        # migrates on boot
docker compose --env-file .env.docker exec app ./server artisan db:seed --force   # optional demo data
```

App: <http://localhost:3000> · Mailpit: <http://localhost:8035>. Override host ports with
`APP_FORWARD_PORT` / `MAILPIT_FORWARD_PORT` (change `APP_URL` to match the app port).

## Development

### Hot reload

- `./air.sh` — Go side: rebuilds and restarts on every change
  (installs `air` via `go install github.com/air-verse/air@latest` if missing).
- `npm run dev` — frontend side: Vite HMR; the app serves assets from the dev server
  as long as `public/hot` exists (created by `npm run dev`).
- Pages render client-side (Inertia + Svelte); there is no SSR process.

### Server-rendered UI (templ + htmx + Alpine on AdminLTE Lite) — migration in progress

The UI is moving from Inertia + Svelte to a Node-free stack. Migrated: the whole **admin
panel** and the whole **member area** (dashboard, projects, members & invitations, team
settings, API tokens, team activity, notifications, profile, 2FA). Still on Svelte until the
auth phase lands: login / magic link / 2FA challenge, onboarding, the invitation landing page,
terms & privacy and the error pages (`views.MigratedPrefixes` lists what templ serves; links
between the two UIs are full page loads).

Controllers keep the plain "validate → flash → redirect" flow: for htmx requests the
`HtmxRedirect` middleware turns the redirect into `HX-Location` (migrated target) or
`HX-Redirect` (Svelte target), and invalid forms may answer `422` with just the form.

| Piece | Where |
|---|---|
| Components / layouts / pages | `app/views/*.templ` (generated `*_templ.go` are committed, so `go build` needs no codegen) |
| Confirmations | `ConfirmModal` + `confirmAction(...)`: one dialog per page, the request goes through `htmx.ajax` |
| Template | `public/ui/vendor/adminlte-2.0.0/` — AdminLTE Lite, one CSS + one JS file, no build step |
| JS | htmx 2.0.11 + Alpine 3.17.5 (vendored) and `public/ui/app.js` (CSRF header, flash toasts, re-init after swaps) |
| Strings | `lang/{en,id}/*.json` (server-side `facades.Lang`) |

```bash
scripts/ui.sh          # regenerate templ code (go tool templ generate)
scripts/ui.sh watch    # regenerate on change; run next to ./air.sh
```

Page layout rules: title + breadcrumb on the left, the page's primary action top-right;
forms in a box with Save/Cancel in the box footer; destructive actions in a separate danger
box behind a confirmation modal; row actions in a `⋯` dropdown at the end of the row.
Validation errors come back as `422` with just the form fragment; successful writes answer
`HX-Location`, so navigation stays SPA-like without a client router.

### Feature switches

Admins switch optional features on/off at **Admin → Features** (global, effective
immediately, activity-logged): projects, invitations, public API (+ token page),
notifications, email change, data export, account deletion, impersonation, server log
viewer. A switched-off feature answers 404 on all its routes (the API with its
`not_found` envelope), disappears from menus and stops side effects; its data is kept.
Register a new one in `app/services/features.go` and guard its routes with
`middleware.Feature("key")`.

### CSRF

State-changing browser requests need the session's CSRF token: htmx sends it from
`<meta name="csrf-token">`, Inertia echoes the `XSRF-TOKEN` cookie, plain forms post `_token`.
The Bearer API is exempt. Tests run with CSRF off (`APP_ENV=testing`); `tests/feature/csrf_test.go`
turns it on.

### Mail in development

Point `MAIL_*` at a catcher (Flock: `127.0.0.1:2525`) and click through the `.eml` files —
magic links, invitations and every other mail live in the message body. To verify the
template engine + layout end to end:

```bash
go run . artisan mail:preview you@example.com
```

Mail copy lives in `resources/views/mail/templates/{key}.{locale}.tmpl` (first line
`Subject: …`, the rest is the HTML body); edit those files to change any email. All mail
goes through `MailService.Send`.

### Console commands

| Command | Purpose |
|---|---|
| `go run . artisan key:generate` | set `APP_KEY` in `.env` |
| `go run . artisan migrate` / `migrate:fresh` | run / re-run migrations |
| `go run . artisan db:seed` | demo dataset |
| `go run . artisan admin:create {email} {name}` | first admin (admins never self-register) |
| `go run . artisan mail:preview {email}` | send a sample template mail (immediately, bypassing the queue) |
| `go run . artisan app:prune` | delete expired tokens, old read notifications and old failed jobs (runs daily via the scheduler) |
| `go run . artisan down` / `up` | framework-level maintenance mode |
| `go run . artisan route:list` | all registered routes |

### Tests & QA gate

```bash
./qa.sh                                                    # full gate: svelte-check + builds + tests
APP_ENV=testing DB_DATABASE=goravel_test go test -p 1 ./... # Go tests only
APP_ENV=testing DB_DATABASE=goravel_test go test ./tests/feature/ -run TestFinalQATestSuite -v
npm run check                                              # svelte-check (must be 0 errors, 0 warnings)
```

`qa.sh` creates the `goravel_test` database if missing and reuses it (tests run
`migrate:fresh` in their bootstrap). Test packages must run with `-p 1` — they share one
database. Feature suites live in `tests/feature/` (HTTP + DB), unit suites in `tests/unit/`.

The same gate runs against every supported engine — the code uses only the ORM query
builder, so switching engines is a `.env` change:

```bash
DB_CONNECTION=mysql ./qa.sh                        # MySQL / MariaDB (port 3306, user root)
DB_CONNECTION=sqlite DB_DATABASE=/tmp/qa.db ./qa.sh # SQLite (file path in DB_DATABASE)
./qa.sh                                            # PostgreSQL (port 5432, user postgres)
```

## Project layout

| Path | Purpose |
|---|---|
| `app/http/controllers/` | web handlers, render Inertia pages (`app.NewInertiaResponse`) |
| `app/http/controllers/admin/` | admin panel handlers |
| `app/http/controllers/api/` | public REST API handlers (§4.7 envelopes) |
| `app/http/middleware/` | `Authenticate`, `NeedsOnboarding`, `TeamAccess`, `AuthenticateToken`, … |
| `app/models/` | GORM models (`users`, `teams`, `team_user`, `projects`, `api_tokens`, …) |
| `app/services/` | business rules — auth, teams, projects, mail, notifications, 2FA, API tokens |
| `app/support/` | shared Inertia props, flash helpers, session identity, token hashing |
| `app/console/commands/` | artisan commands (`admin:create`, `mail:preview`) |
| `database/migrations/` | schema; register new ones in `database/kernel.go` |
| `database/seeders/` | demo dataset |
| `lang/{en,id}/` | server-side strings (notifications, API errors) via `facades.Lang` |
| `resources/views/mail/templates/` | mail templates, one file per key × locale |
| `resources/js/pages/` | Inertia pages (Svelte 5 runes) |
| `resources/js/layouts/` | `app` (member), `guest` (auth/legal), `admin`, `shell` (errors) |
| `resources/js/components/ui/` | shadcn-svelte components — generated, never hand-edit |
| `resources/js/lib/i18n/` | client strings (`en.json` / `id.json`) — every UI string lives in both |
| `routes/` | route map — must match §6 of `PRD.md` |
| `docs/api.md` | public REST API reference (`/api/v1`, Bearer tokens) |
| `tests/` | feature suites (HTTP + DB) and unit suites |
| `qa.sh` | `npm run check` + `npm run build` + `go test` — must stay green |

## How to add a team-scoped module

Mirror the Projects module (M4):

1. **Migration + model** — create `database/migrations/<timestamp>_<name>.go` with a
   `team_id` foreign key (`CascadeOnDelete`), add the model in `app/models/`, and
   register the migration in `database/kernel.go`.
2. **Service** — `app/services/<module>_service.go` owns every rule: each query filters
   `team_id` (D6), `Find(team, id)` returns a `Err<Module>NotFound` for ids from other
   teams, and writes require `PermissionsFor(team, actor).Can("manage_<module>")`
   (add the flag in `team_permission.go` and grant it to roles in `RolePermissions` if the module needs its own).
3. **Controller** — `app/http/controllers/<module>_controller.go`: validate with
   `ctx.Request().Validate` (e.g. `required|string|max:120`), answer missing rows with
   `app.NewInertiaError(ctx, 404)`, flash a lang key on success/refusal and redirect
   back to the index (§4.4).
4. **Routes** — register under the `team` group in `routes/web.go` and add the paths to
   the route map in `PRD.md` §6 first; routes outside that table are forbidden.
5. **UI + tests** — pages in `resources/js/pages/<module>/` (gate action buttons with
   `currentTeam.permissions.…`), strings in both `resources/js/lib/i18n/{en,id}.json`,
   and a feature suite in `tests/feature/` covering CRUD, cross-team isolation (→ 404)
   and the permission gate.

## Deployment

### Build

```bash
./prod.sh              # linux/amd64 (default) → bin/server-linux-amd64
./prod.sh arm64        # linux/arm64 → bin/server-linux-arm64
```

Output: static, stripped, single binary (lang + views + `public/build` embedded).
Or manually:

```bash
npm ci && npm run build                                   # → public/build/ (client + manifest)
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -ldflags "-s -w" -o bin/server-linux-amd64 .
```

Ship: `bin/server-linux-<arch>`, `.env` and a writable `storage/` (sessions + logs). `lang/`,
`resources/views/` and `public/build/` are compiled into the binary (disk copies take
precedence in development, see `app/support/assets.go`). `public/hot` must **not** exist
in production (it is only created by `npm run dev`).

### Configure

Production `.env` essentials:

```ini
APP_ENV=production
APP_DEBUG=false
APP_URL=https://your-domain.example      # public URL — magic links are built from it
APP_KEY=<keep stable and backed up>      # encrypts 2FA secrets; rotating it invalidates them
DB_HOST=…  DB_PORT=5432  DB_DATABASE=…  DB_USERNAME=…  DB_PASSWORD=…
MAIL_HOST=…  MAIL_PORT=587  MAIL_USERNAME=…  MAIL_PASSWORD=…
MAIL_FROM_ADDRESS=noreply@your-domain.example  MAIL_FROM_NAME="Your App"
SESSION_DRIVER=file                      # sessions land on disk — keep storage/ persistent
SESSION_SECURE=true                      # HTTPS only: the session cookie never travels over plain HTTP
QUEUE_CONNECTION=database                # mail is queued and retried; never blocks a request
HTTP_PROXY_HEADER=X-Real-IP              # behind a reverse proxy: real client IP for rate limits + audit log
HTTP_TRUSTED_PROXIES=127.0.0.1           # proxy IPs/CIDRs allowed to set that header (comma-separated)
```

Without `HTTP_PROXY_HEADER` + `HTTP_TRUSTED_PROXIES` every request behind a proxy carries the
proxy's IP, so per-IP rate limits (magic links) would be shared by all users. The header is
only honored from the listed proxies, so clients can't spoof it.

Optional tuning: `QUEUE_CONCURRENCY` (default 2), `RUN_QUEUE_WORKER` / `RUN_SCHEDULER`
(default `true`), retention windows `PRUNE_NOTIFICATIONS_DAYS` (90), `PRUNE_FAILED_JOBS_DAYS`
(30), `PRUNE_ACTIVITY_LOGS_DAYS` (0 = keep the audit trail forever), `PRUNE_SCHEDULE`
(cron, default `0 3 * * *`).

### First boot and every deploy

```bash
./bin/server-linux-amd64 artisan migrate             # run after every release (never destructive)
./bin/server-linux-amd64 artisan admin:create admin@your-domain.example "Your Name"   # once
```

### Processes

| Process | Command | Notes |
|---|---|---|
| App | `./bin/server-linux-amd64` | listens on `APP_HOST:APP_PORT`, also serves `/build` assets |

The same binary also runs the **queue worker** (database driver: outgoing mail, retried with
backoff, failures land in `failed_jobs`) and the **scheduler** (`app:prune` daily) as
goroutines, and shuts all three down gracefully on `SIGTERM` (up to 60 s). To scale the web
tier horizontally, run extra replicas with `RUN_QUEUE_WORKER=false RUN_SCHEDULER=false` (both
are safe to run on several instances, this only avoids redundant work).

Health probe: `GET /up` → `200 {"status":"ok"}` when the database answers, `503` otherwise.
It sets no cookie and stays up in maintenance mode — point load balancers, Docker
`HEALTHCHECK` and uptime monitors at it.

Run it under systemd/supervisor/Docker. A reverse proxy (nginx, Caddy) terminates TLS
and forwards to the app port; no websocket config is needed (HMR is dev-only).

Sketch for nginx:

```nginx
server {
    listen 443 ssl;
    server_name your-domain.example;
    location / {
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
        proxy_pass http://127.0.0.1:3000;
    }
}
```

### Operations notes

- **Storage** — `storage/` must be writable: sessions (`SESSION_DRIVER=file`) and logs.
  Back it with a persistent volume or move the session driver.
- **Backups** — the database is the only state that matters (sessions/logs are ephemeral;
  queued mail lives in the `jobs` table).
- **Failed mail** — after 5 attempts a mail lands in `failed_jobs` (payload + error) and is
  logged; inspect it there. Rows are pruned after `PRUNE_FAILED_JOBS_DAYS`.
  Users can export their own data and delete their account at any time (admin panel can
  do it for them too).
- **Maintenance** — a setting in the admin panel returns a friendly 503 to the member app
  (admin panel and `/api/v1` stay reachable); `./bin/server-linux-amd64 artisan down` is the
  framework-level variant.
- **Mail** — configure real SMTP before launch; templates are files under
  `resources/views/mail/templates/`, and `mail:preview` sends a sample through the full pipeline.
- **Upgrades** — pull, `npm ci && npm run build`, `go build`, restart the app,
  then `./bin/server-linux-amd64 artisan migrate`.

## Public API

Team-scoped REST API with Bearer tokens — auth, error format, rate limits and curl
examples are documented in [`docs/api.md`](./docs/api.md). Tokens are created in the web
app under **Team → Settings → API tokens** and are shown only once.

## License

MIT — see [`LICENSE`](./LICENSE).
