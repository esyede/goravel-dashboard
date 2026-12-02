# SaaS Starter (Goravel + templ + htmx + AdminLTE)

A multi-tenant SaaS starter kit in Go. Server-rendered UI (templ on AdminLTE Lite, htmx +
Alpine), **no Node.js** — the whole app ships as one binary.

**Features**

- **Auth** — passwordless magic links (users + admins), optional 2FA (TOTP + recovery codes)
- **Teams** — one team per user, roles (`admin` / `editor` / `viewer`), email + link invitations
- **Content** — dashboard banner carousel and news (drafts, scheduling, reader counts)
- **Account** — profile, EN/ID, email change, notifications, devices (sign out, new-device
  alerts), KYC (ID photo + selfie), data export, account deletion
- **Billing (optional, off by default)** — paid plans with TriPay invoices (VA, QRIS, e-wallet, retail), trial, renewals, grace period
- **Admin panel** — users, teams, KYC review, banners and news, plans and invoices, impersonation, activity log, server logs,
  system settings (incl. limits) and feature switches
- **API** — read-only REST `/api/v1` with team-scoped Bearer tokens ([docs/api.md](./docs/api.md))

The spec is [`PRD.md`](./PRD.md): route map (§6), schema (§5) and rules (§2, §5) are the
source of truth.

## Requirements

Go 1.26+ · no database to install: development runs on SQLite (`go run . artisan serve`);
production uses PostgreSQL or MySQL via `DB_CONNECTION` · a mail catcher: Docker
(`docker compose up -d mailpit` → SMTP `127.0.0.1:1026`, inbox <http://localhost:8035>) or the
[mailpit](https://mailpit.axllent.org) binary (`go install github.com/axllent/mailpit@latest`,
then `mailpit --smtp-bind-addr 127.0.0.1:1026`) · optional: [air](https://github.com/air-verse/air)
for hot reload.

## Run locally

```bash
go run . artisan serve                # same command on Linux, macOS and Windows
go run . artisan db:seed              # optional demo data, once
```

`serve` needs no setup: it copies `.env.example` to `.env` (SQLite at `storage/dev.sqlite`),
sets `APP_KEY` and runs the migrations on every start, then serves on <http://localhost:3000>.

Log in as `demo@saas.test` (team **Acme Inc**); the admin panel is at `/admin` with
`admin@saas.test`. Links arrive in your mail catcher.

**Docker** (production build + PostgreSQL + Mailpit):

```bash
printf 'APP_KEY=%s\n' "$(LC_ALL=C tr -dc 'A-Za-z0-9' </dev/urandom | head -c 32)" > .env.docker
docker compose up -d --build
docker compose exec app ./server artisan db:seed --force   # optional
```

App <http://localhost:3000> · Mailpit <http://localhost:8035>.

The container takes its settings from `docker/app.env` (defaults: production, no debug, `APP_URL`
`http://localhost:3000`) and `.env.docker` (`APP_KEY`, plus anything you override, e.g. `APP_URL` for
another host or port). The project's `.env` is for running on the host and is never read for them,
so the two setups cannot leak into each other. Keep `APP_KEY` in `.env.docker` stable (see "Rotating
APP_KEY").

## Develop

| What | Where |
|---|---|
| Pages & components | `app/views/*.templ` — run `go tool templ generate` (generated files are committed) |
| Handlers | `app/http/controllers/` (member), `…/admin/`, `…/api/` |
| Business rules | `app/services/` |
| Routes | `routes/{web,admin,api}.go` — must match `PRD.md` §6 |
| Strings | `lang/{en,id}/*.json` — both locales keep identical keys |
| Mail | `resources/views/mail/templates/{key}.{locale}.tmpl`, sent only via `MailService.Send` |
| Assets | `public/ui/` (AdminLTE Lite, htmx, Alpine vendored + `app.js` / `app.css`) |
| Feature switches | register in `app/services/features.go`, guard routes with `middleware.Feature` |

Conventions: controllers validate → flash → redirect (htmx gets `HX-Location`); invalid htmx
forms answer `422` with the form; every state-changing request carries the CSRF token; every
team query filters `team_id` from the URL.

**Adding a team-scoped module:** migration with `team_id` (cascade) → model → service that
filters `team_id` and checks a capability from `team_permission.go` → controller → routes
(add them to `PRD.md` §6 first) → templ page + nav item → `lang/{en,id}` → feature test
(CRUD, cross-team 404, permission gate).

**Plans, tiers, contracts (entitlements):** the core never knows about plans. It asks
`services.TeamLimit(team, key)` and `services.TeamAllows(ctx, team, key)`; with no provider the admin
settings and feature switches answer. To sell plans (or tiers, or anything), implement
`services.EntitlementProvider` and register it at boot with `services.RegisterEntitlementProvider` —
return `ok=false` for anything it has no opinion on. The admin's feature switches always win.

**Billing:** switch the `billing` feature on in Admin → Settings → Features after configuring at least one
payment gateway, and register `APP_URL/api/webhooks/{gateway}` as the callback URL in that provider's
dashboard. The Billing settings modal (Admin → Settings → Features → Billing → Settings) lists every
registered gateway, each with its own settings and "Test connection". TriPay ships built in (mode,
merchant code, API key, private key; keys stored encrypted). Callback `APP_URL/api/webhooks/tripay`.
Plans (prices and what each includes) are managed in Admin → Billing → Plans.

**Feature settings:** each feature's own settings (invite limit and expiry, trial/grace/renewal days,
dashboard counts, token lifetime, device limit, KYC photo size, notification retention) are edited in
its Settings modal on Admin → Settings → Features; SMTP and retention are cards on Settings → System.
Everything that can live in the database does, so `.env` keeps only infrastructure (`APP_KEY`, `APP_URL`,
database, queue, session). Read order: value saved in the panel → environment variable (fallback,
shown as "From env" so older `.env` deployments keep working; saving the field moves it to the
database) → default. Secrets are encrypted with `APP_KEY` (see "Rotating APP_KEY").

**Rotating APP_KEY** (e.g. it leaked): secret settings, 2FA secrets and KYC photos are encrypted with
it; everything else is hashed and unaffected. Put the new key in `APP_KEY`, then

```bash
OLD_APP_KEY='<old key>' ./server artisan app:rotate-key --dry-run   # counts only
OLD_APP_KEY='<old key>' ./server artisan app:rotate-key             # re-encrypts
```

restart the app and run it once more (it skips what is already rotated and picks up anything written
with the old key before the restart). It works in batches of 200 rows with a short pause
(`--batch`, `--pause`), one KYC file at a time, and stops before writing anything when `OLD_APP_KEY`
is wrong. If the database leaked together with the old key, also replace the TriPay keys and the
SMTP password at their providers.

**Adding a payment gateway** (Midtrans, Xendit, …): one file in `app/services/` implementing
`services.PaymentGateway` (channels, create payment, verify + parse callback) that calls
`services.RegisterPaymentGateway` in `init()` — see `tripay.go`. To configure it from the admin
panel, also implement `Settings() []services.SettingField` (its credentials, mode, …: they get their
own modal in the Billing settings, secrets encrypted, an `Env` variable wins) and optionally
`Test() error` ("Test connection"). Every configured gateway is active at once; nothing else in billing
changes. Which provider serves which method is set per **payment channel**
(Admin → Billing → Payment channels: import from a provider, then edit, re-route or switch channels off).

**Commands**

| Command | Purpose |
|---|---|
| `artisan migrate` / `migrate:fresh` | schema |
| `artisan db:seed` | demo data |
| `artisan admin:create {email} {name}` | create an admin (admins never self-register) |
| `artisan mail:preview {email}` | send a sample mail through the template pipeline |
| `artisan app:prune` | delete expired tokens, old notifications and failed jobs (runs daily) |
| `artisan billing:run` | issue renewal invoices, send reminders, expire overdue invoices (runs every 5 minutes) |
| `artisan news:notify` | notify members of news whose publication time has come (runs every minute) |

(prefix with `go run .` in development, `./bin/server-linux-<arch>` in production)

## Test

```bash
./qa.sh     # templ up to date + go vet + all tests (creates goravel_test if missing)
```

Tests run against `goravel_test` with `-p 1` (one shared database). `DB_CONNECTION=mysql ./qa.sh`
or `DB_CONNECTION=sqlite DB_DATABASE=/tmp/qa_test.db ./qa.sh` run the same gate on other engines
(the name must contain "test": every wipe goes through that guard).

## Deploy

```bash
./prod.sh            # → bin/server-linux-amd64 (./prod.sh arm64 for arm64)
```

Ship the binary, `.env` and a writable, persistent `storage/` (sessions, logs and, with the
default `FILESYSTEM_DISK=local`, the uploads under `storage/app`: encrypted KYC files, banner and
news images). With `FILESYSTEM_DISK=s3` the uploads go to an S3-compatible bucket instead (AWS
S3, Cloudflare R2, MinIO; `AWS_*` in `.env.example`); keep it private. Switching disk does not
move existing files: copy `storage/app/{kyc,banners,news-images}` to the bucket under the same
keys first. On every release:

```bash
./bin/server-linux-amd64 artisan migrate
./bin/server-linux-amd64 artisan admin:create admin@example.com "Your Name"   # first deploy only
```

Production `.env` essentials:

```ini
APP_ENV=production
APP_DEBUG=false
APP_URL=https://your-domain.example   # magic links and email links are built from it
APP_KEY=…                             # keep stable and backed up: 2FA secrets, KYC files and stored keys/passwords depend on it
DB_*=…                                # SMTP, gateways, limits: Admin → Settings
SESSION_SECURE=true
QUEUE_CONNECTION=database
HTTP_PROXY_HEADER=X-Real-IP           # behind a proxy: real client IP …
HTTP_TRUSTED_PROXIES=127.0.0.1        # … only from these proxies
```

The binary also runs the mail queue worker and the daily scheduler; for extra web replicas set
`RUN_QUEUE_WORKER=false RUN_SCHEDULER=false`. Put a TLS proxy (nginx, Caddy) in front of the
app port. Health check: `GET /up` (`200` when the database answers, `503` otherwise).

## Backups and restore

Switch on **Backup** in Admin → Settings → Features and choose its disk (`s3` keeps the archives
off the server; `local` puts them in `storage/app/backups`). The scheduler then runs
`artisan app:backup` on `BACKUP_SCHEDULE` (default `30 2 * * *`) and keeps the newest archives
(7 by default); Admin → Backups lists them, runs one now, downloads and deletes. Each
`backup-YYYYMMDD-HHMMSS.zip` holds `database/<table>.jsonl` (every row, read through the
Goravel query builder: no `pg_dump` / `mysqldump` needed), the uploads under `uploads/` and
`manifest.json`. Tables are read one after another, so run backups in quiet hours.

**`APP_KEY` is not in the archive.** 2FA secrets, KYC photos and stored keys are encrypted with
it: keep it in a password manager, apart from the backups, and restore with the same key.

```bash
# a backup on the backup disk, or a downloaded .zip
./server artisan app:restore backup-20261202-023000.zip
./server artisan app:restore /path/to/backup-20261202-023000.zip --force   # no prompt
```

`app:restore` runs the migrations, then replaces every row in one transaction (a failure leaves
the database as it was) and writes the uploads back to the uploads disk. Restart the app
afterwards so every server drops what it cached.

## License

MIT — see [`LICENSE`](./LICENSE).
