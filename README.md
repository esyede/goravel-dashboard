# SaaS Starter (Goravel + templ + htmx + AdminLTE)

A multi-tenant SaaS starter kit built on [Goravel](https://goravel.dev) (Go). The UI is
server-rendered with [templ](https://templ.guide) on the AdminLTE Lite template, enhanced
with htmx and Alpine.js — **no Node.js toolchain**: one Go binary carries the whole app.

- **Auth** — passwordless magic links (users + admins), 2FA (TOTP + single-use recovery codes)
- **Teams** — one team per user; per-member roles (`admin` / `editor` / `viewer`) set by the owner,
  email + share-link invitations (the owner can invite at most 5 people), member management, ownership rules
- **Team workspace** — dashboard with checklist/activity/members, team settings, API
  tokens and an activity log (add your own team-scoped modules, see below)
- **Account** — profile, locale (EN/ID), email change, 2FA management, notifications inbox,
  self-service JSON data export and account deletion (GDPR-style, audit rows anonymized)
- **Admin panel** — users (search, suspend, impersonate, CSV/JSON export), teams, system
  settings, activity log, server log viewer, and **feature switches** (turn optional modules on/off)
- **Public REST API** — versioned `/api/v1` with team-scoped Bearer tokens ([docs](./docs/api.md))
- **Platform** — terms & privacy pages with recorded consent, maintenance mode, i18n (EN/ID), dark mode

The full specification lives in [`PRD.md`](./PRD.md) — the route map (§6), schema (§5) and
invariants (§2) are the source of truth for anything not covered here.

## Tech stack

| Layer | Choice |
|---|---|
| Backend | Goravel 1.18 (Go) — routing, GORM ORM, validation, sessions, mail, i18n, queue, scheduler |
| Views | templ components (`app/views`), compiled into the binary |
| UI | AdminLTE Lite (one CSS + one JS file), htmx 2 (requests, swaps, boosted navigation), Alpine.js 3 (local state) — all vendored under `public/ui`, no build step |
| Database | PostgreSQL (default), MySQL/MariaDB or SQLite — switched via `DB_CONNECTION` |

## Prerequisites

- **Go** 1.26+ (nothing else to install: templ runs as `go tool templ`)
- **Database** — PostgreSQL (default), MySQL or SQLite; switch with `DB_CONNECTION`.
  With Flock's Postgres: `localhost:5432`, user `postgres`
- **SMTP** — any provider; with Flock's mail catcher: `localhost:2525`, mails land as
  `.eml` files under `~/.local/share/flock/mail/default/`
- Optional: **air** (hot reload, auto-installed by `./dev.sh`), **psql** or **mysql**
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
go mod download                       # deps
go run . artisan migrate              # create tables
go run . artisan db:seed              # optional: demo data
./dev.sh                              # app on :3000 with hot reload (or: go run .)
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

`./dev.sh` runs [air](https://github.com/air-verse/air): every change to `.go`, `.templ`,
`lang/*.json` or `public/ui` assets regenerates the templ code and restarts the server.
Without air: `go tool templ generate && go run .` (or `scripts/ui.sh watch` next to it).

### UI (templ + htmx + Alpine on AdminLTE Lite)

| Piece | Where |
|---|---|
| Layouts / pages / components | `app/views/*.templ` (the generated `*_templ.go` are committed, so `go build` needs no codegen; `qa.sh` fails when they are stale) |
| Page context | `views.Page` (`NewPage` / `NewAdminPage`): user, team, permissions, features, flash, errors, CSRF token |
| Template | `public/ui/vendor/adminlte-2.0.0/` — AdminLTE Lite, one CSS + one JS file |
| JS | htmx 2.0.11 + Alpine 3.17.5 (vendored) and `public/ui/app.js` (CSRF header, flash toasts, chart/widget init after swaps, autosubmit selects) |
| Project CSS | `public/ui/app.css` — small layer over the template's CSS variables |
| Confirmations | `ConfirmModal` + `confirmAction(...)`: one dialog per page, the request goes through `htmx.ajax` |
| Strings | `lang/{en,id}/*.json` via `facades.Lang` (`p.T`, `p.Tf`, `p.Count`) |

Controllers keep the plain "validate → flash → redirect" flow; for htmx requests the
`HtmxRedirect` middleware turns the redirect into `HX-Location` (in-app navigation, URL
pushed). Invalid forms answer `422` with just the form so typed values stay; error pages
(`views.RenderError`) pick the admin shell, the member shell or the guest card.

Page layout rules: title + breadcrumb on the left, the page's primary action top-right;
forms in a box with Save/Cancel in the box footer; destructive actions in a separate danger
box behind a confirmation modal; row actions in a `⋯` dropdown at the end of the row.

### Feature switches

Admins switch optional features on/off at **Admin → Features** (global, effective
immediately, activity-logged): invitations, public API (+ token page),
notifications, email change, data export, account deletion, impersonation, server log
viewer. A switched-off feature answers 404 on all its routes (the API with its
`not_found` envelope), disappears from menus and stops side effects; its data is kept.
Register a new one in `app/services/features.go` and guard its routes with
`middleware.Feature("key")`.

### CSRF

State-changing browser requests need the session's CSRF token: htmx sends it from
`<meta name="csrf-token">` (`X-CSRF-TOKEN`), plain forms post `_token`.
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
./qa.sh                                                    # full gate: templ up to date + go vet + tests
APP_ENV=testing DB_DATABASE=goravel_test go test -p 1 ./... # tests only
APP_ENV=testing DB_DATABASE=goravel_test go test ./tests/feature/ -run TestFinalQATestSuite -v
```

`qa.sh` creates the `goravel_test` database if missing and reuses it (tests run
`migrate:fresh` in their bootstrap). Test packages must run with `-p 1` — they share one
database. Feature suites live in `tests/feature/` (HTTP + DB), unit suites in `tests/unit/`.
Guard suites keep the UI honest: every page renders without templ sanitization placeholders
or raw lang keys, every icon a template uses exists in AdminLTE Lite, and every literal lang
key used in views/controllers exists in `lang/en`.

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
| `app/http/controllers/` | web handlers, render templ pages (`views.Render`) |
| `app/http/controllers/admin/` | admin panel handlers |
| `app/http/controllers/api/` | public REST API handlers (§4.7 envelopes) |
| `app/http/middleware/` | `Authenticate`, `NeedsOnboarding`, `TeamAccess`, `Feature`, `VerifyCsrf`, `HtmxRedirect`, … |
| `app/views/` | templ layouts, pages and components + `Page` context |
| `app/models/` | GORM models (`users`, `teams`, `team_user`, `api_tokens`, …) |
| `app/services/` | business rules — auth, teams, invitations, mail, notifications, 2FA, API tokens, features |
| `app/support/` | flash helpers, session identity, token hashing, embedded assets |
| `app/jobs/` | queue jobs (mail delivery) |
| `app/console/commands/` | artisan commands (`admin:create`, `mail:preview`, `app:prune`) |
| `database/migrations/` | schema; register new ones in `database/kernel.go` |
| `database/seeders/` | demo dataset |
| `lang/{en,id}/` | every UI and server string — both locales keep identical keys |
| `public/ui/` | AdminLTE Lite, htmx, Alpine (vendored) + `app.js` / `app.css` |
| `resources/views/mail/templates/` | mail templates, one file per key × locale |
| `resources/views/legal/` | terms & privacy content per locale |
| `routes/` | route map — must match §6 of `PRD.md` |
| `docs/api.md` | public REST API reference (`/api/v1`, Bearer tokens) |
| `tests/` | feature suites (HTTP + DB) and unit suites |
| `qa.sh` | templ up to date + `go vet` + `go test` — must stay green |

## How to add a team-scoped module

The kit ships no example module; follow this recipe (the invitation and API token
flows show each step in practice):

1. **Migration + model** — create `database/migrations/<timestamp>_<name>.go` with a
   `team_id` foreign key (`CascadeOnDelete`), add the model in `app/models/`, and
   register the migration in `database/kernel.go`.
2. **Service** — `app/services/<module>_service.go` owns every rule: each query filters
   `team_id` (D6), `Find(team, id)` returns a `Err<Module>NotFound` for ids from other
   teams, and writes require `PermissionsFor(team, actor).Can("manage_<module>")`
   (add the flag in `team_permission.go`, grant it to roles in `RolePermissions` — e.g.
   `editor` — and define the gate ability in `team_gate.go`).
3. **Controller** — `app/http/controllers/<module>_controller.go`: validate with
   `ctx.Request().Validate` (e.g. `required|string|max:120`), answer missing rows with
   `views.RenderError(ctx, 404)`, flash a lang key on success/refusal and redirect
   back to the index (§4.4); for htmx forms answer `422` with the form fragment.
4. **Routes** — register under the `team` group in `routes/web.go` and add the paths to
   the route map in `PRD.md` §6 first; routes outside that table are forbidden.
5. **UI + tests** — pages in `app/views/<module>.templ` (build on `components.templ` /
   `widgets.templ`; gate action buttons with `p.Team` permissions, add the nav item in
   `layout.templ`), strings in
   `lang/{en,id}/<module>.json`, optionally a feature switch (`services/features.go` +
   `middleware.Feature`), and a feature suite in `tests/feature/` covering CRUD, cross-team
   isolation (→ 404) and the permission gate.

## Deployment

### Build

```bash
./prod.sh              # linux/amd64 (default) → bin/server-linux-amd64
./prod.sh arm64        # linux/arm64 → bin/server-linux-arm64
```

Output: static, stripped, single binary (UI assets, lang and templates embedded).
Or manually:

```bash
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -ldflags "-s -w" -o bin/server-linux-amd64 .
```

Ship: `bin/server-linux-<arch>`, `.env` and a writable `storage/` (sessions + logs). `lang/`,
`resources/views/` and `public/ui/` are compiled into the binary (disk copies take
precedence in development, see `app/support/assets.go`).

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
| App | `./bin/server-linux-amd64` | listens on `APP_HOST:APP_PORT`, also serves the `/ui` assets (versioned URLs are cached as immutable) |

The same binary also runs the **queue worker** (database driver: outgoing mail, retried with
backoff, failures land in `failed_jobs`) and the **scheduler** (`app:prune` daily) as
goroutines, and shuts all three down gracefully on `SIGTERM` (up to 60 s). To scale the web
tier horizontally, run extra replicas with `RUN_QUEUE_WORKER=false RUN_SCHEDULER=false` (both
are safe to run on several instances, this only avoids redundant work).

Health probe: `GET /up` → `200 {"status":"ok"}` when the database answers, `503` otherwise.
It sets no cookie and stays up in maintenance mode — point load balancers, Docker
`HEALTHCHECK` and uptime monitors at it.

Run it under systemd/supervisor/Docker. A reverse proxy (nginx, Caddy) terminates TLS
and forwards to the app port; no websocket config is needed.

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
- **Upgrades** — pull, `go build` (or `./prod.sh`), restart the app,
  then `./bin/server-linux-amd64 artisan migrate`.

## Public API

Team-scoped REST API with Bearer tokens — auth, error format, rate limits and curl
examples are documented in [`docs/api.md`](./docs/api.md). Tokens are created in the web
app under **Team → Settings → API tokens** and are shown only once.

## License

MIT — see [`LICENSE`](./LICENSE).
