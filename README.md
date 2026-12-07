# SaaS Starter (Goravel + templ + htmx + AdminLTE)

A multi-tenant SaaS starter kit in Go. Server-rendered UI (templ on AdminLTE Lite, htmx +
Alpine), **no Node.js** — the whole app ships as one binary.

**Features**

- **Auth** — passwordless magic links (users + admins), optional 2FA (TOTP + recovery codes)
  with optional passkeys (WebAuthn) in place of the app code; both off by default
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
production uses MySQL/MariaDB (`DB_CONNECTION=mysql`), PostgreSQL or SQLite · no mail catcher to install:
development stores every mail as an HTML file in `storage/mail/` (open it in a browser,
links work) · optional: [air](https://github.com/air-verse/air) for hot reload.

## Run locally

```bash
go run . artisan serve                # same command on Linux, macOS and Windows
go run . artisan db:seed              # optional demo data, once
go run . artisan migrate:fresh --seed # wipe the database and rebuild the demo data
```

`serve` needs no setup: without a `.env` it copies `.env.example` to `.env` (SQLite at
`storage/dev.sqlite`); an existing `.env` is used as it is, database included. It sets `APP_KEY`
when missing and runs the migrations on every start, then serves on <http://localhost:3000>.

**While coding, run `./air.sh` instead** (needs `go install github.com/air-verse/air@latest`):
it regenerates templ, rebuilds and restarts the server whenever a `.go`, `.templ`, `.tmpl`,
`.json`, `.css` or `.js` file changes, and open pages reload themselves once the new server is
up (`DEV_LIVE_RELOAD`, honoured only with `APP_ENV=local`). Run `serve` once first, and again
after adding a migration: air starts the server directly, without `serve`'s setup and migrations.

Log in as `demo@saas.test` (team **Acme Inc**); the admin panel is at `/admin` with
`admin@saas.test`. Links arrive as HTML files in `storage/mail/` — open the newest one
in a browser and click through.

The demo data covers 90 days of history: 40 members in 11 teams with every role, invitations
in every state, members who were removed or left, a deleted team and a deleted account, KYC in
every status, devices, API tokens, news and banners, notifications, the activity trail, and
every billing state (billing stays off until it is switched on in Features). Every account
signs in at `<name>@saas.test`. `hana@saas.test` and the second admin `ops@saas.test` have 2FA,
used once `security.two_factor_enabled` is on: the secret and recovery codes are in
`database/seeders/demo_security.go`.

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

**2FA and passkeys** are switched on in Admin → Settings → System → Security (both off by default).
Once an account has 2FA, it can add passkeys (Touch ID, Windows Hello, a phone or a security key)
on its 2FA page with a current app code; the login challenge then offers "Use a passkey" before
the code. Recovery codes stay the fallback, and turning 2FA off removes the passkeys. Browsers
only allow passkeys over HTTPS (or `localhost`), and a passkey only works on the `APP_URL` domain
it was created for: moving the app to another domain means adding passkeys again.

**Rotating APP_KEY** (e.g. it leaked): secret settings, 2FA secrets and KYC photos are encrypted with
it; everything else is hashed and unaffected. Put the new key in `APP_KEY`, then

```bash
OLD_APP_KEY='<old key>' ./server artisan app:rotate-key --dry-run   # counts only
OLD_APP_KEY='<old key>' ./server artisan app:rotate-key             # re-encrypts
```

it runs beside the live app, so no downtime is needed. Restart the app and run it once more (it skips what is already rotated and picks up anything written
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
| `artisan queue:release-stale` | requeue jobs left reserved by a worker that died (runs every 5 minutes) |

(prefix with `go run .` in development, `./bin/server-linux-<arch>` in production)

## Test

```bash
./qa.sh     # templ up to date + go vet + all tests under -race
```

Tests run on MySQL/MariaDB by default (`DB_HOST`, `DB_PORT`, `DB_USERNAME`, `DB_PASSWORD`);
`DB_CONNECTION=postgres ./qa.sh` and `DB_CONNECTION=sqlite DB_DATABASE=/tmp/qa_test.db ./qa.sh`
run the same gate on the other engines. Each test package gets its own database, named after
`DB_DATABASE` (default `goravel_test`) plus the package (`goravel_test_feature`,
`goravel_test_unit`; for SQLite before the file extension), created when missing, so the packages
run side by side; no database client is needed. The name must contain "test": every wipe goes
through that guard. Without an `APP_KEY` the tests make a random one for the run.

For throwaway databases, keep their data in memory, e.g.
`docker run -d --tmpfs /var/lib/mysql -e MYSQL_ALLOW_EMPTY_PASSWORD=yes -p 3306:3306 mysql:8.4`
(`--tmpfs /var/lib/postgresql/data` for `postgres:17-alpine`). CI (`.github/workflows/ci.yml`)
runs this gate on SQLite, MySQL 8.4, MariaDB 11.4 and PostgreSQL 17, builds the container image
and fails on new known vulnerabilities (govulncheck) on every push to `main` and every pull
request.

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

Or as a container image (distroless, non-root, the same static binary):

```bash
docker build --build-arg VERSION=$(git describe --tags --always) -t saas-starter .
docker run --rm --env-file prod.env -v app-storage:/app/storage saas-starter artisan migrate
docker run -d --env-file prod.env -v app-storage:/app/storage -p 3000:3000 --stop-timeout 75 saas-starter
```

The image is configured through environment variables (the keys below; no `.env` file inside) and
logs to stdout. `/app/storage` is its only writable path: keep it on a volume, or use `FILESYSTEM_DISK=s3`
and a server database. Give it 75 seconds to stop so running jobs finish.

Production `.env` essentials:

```ini
APP_ENV=production
APP_DEBUG=false
APP_URL=https://your-domain.example   # magic links and email links are built from it; passkeys are bound to its domain
APP_KEY=…                             # keep stable and backed up: 2FA secrets, KYC files and stored keys/passwords depend on it
DB_*=…                                # SMTP, gateways, limits: Admin → Settings
SESSION_SECURE=true
QUEUE_CONNECTION=database
HTTP_PROXY_HEADER=X-Real-IP           # behind a proxy: real client IP …
HTTP_TRUSTED_PROXIES=127.0.0.1        # … only from these proxies
```

Logs go to `storage/logs` (daily files, 7 kept; `info` and up in production). Set `LOG_STDOUT=true`
to also write them to stdout for a container or the systemd journal, and `LOG_REQUESTS=true` for one
line per request. Every response carries an `X-Request-Id` (the proxy's, or a new one); a crash is
logged with that id and its stack trace.

With `APP_ENV=production` the server refuses to start (exit code 1, the reason on stderr and in
the log) while `APP_DEBUG` is on, `APP_URL` is missing or points at localhost, or `MAIL_DRIVER` is
`dev`; a missing or malformed `APP_KEY` is refused in every environment. Other environments only
log a warning.

The binary also runs the mail queue worker and the daily scheduler; for extra web replicas set
`RUN_QUEUE_WORKER=false RUN_SCHEDULER=false`. More than one instance needs `CACHE_STORE=redis` and
`SESSION_DRIVER=redis`: the memory cache and file sessions are per instance, so rate limits would
multiply and sign-ins would not follow a visitor across instances (production logs a warning while
they are left on). Backups, restores and archive deletions take a lock in the database and never
overlap, whatever the cache store. Put a TLS proxy (nginx, Caddy) in front of the
app port. Probes: `GET /up` is liveness (`200` while the process serves, nothing else checked),
`GET /ready` is readiness (`503` once shutdown begins or while the database does not answer). Point
the load balancer at `/ready` and restarts at `/up`; `SHUTDOWN_DRAIN_SECONDS` (e.g. `5`) keeps serving
that long after SIGTERM so the balancer sees `/ready` fail first.

## Backups and restore

Switch on **Backup** in Admin → Settings → Features and choose its disk (`s3` keeps the archives
off the server; `gdrive` sends them to a Google Drive; `local` puts them in
`storage/app/backups`). The modal is a four-step wizard (disk, settings, test, save) that shows
only the chosen disk's settings. The `s3` bucket (AWS S3, R2,
MinIO, …: access key, secret, region, bucket, endpoint) is set there and stored in the database,
the uploads' `AWS_*` values the fallback for empty fields; a bucket of its own keeps the backups
apart from the uploads. **Test connection** (every disk; Google Drive once connected) writes, finds
and deletes a small file in the backup folder, so a wrong key or bucket shows before the first
backup; the s3 test uses the values as filled in, saved or not. The scheduler then runs `artisan app:backup` on `BACKUP_SCHEDULE`
(default `30 2 * * *`) and keeps the newest archives (7 by default); Admin → Backups lists them,
runs one now, downloads and deletes. Each `backup-YYYYMMDD-HHMMSS.zip` holds
`database/<table>.jsonl` (every row, read through the Goravel query builder: no `pg_dump` /
`mysqldump` needed) and `manifest.json`. Tables are read one after another, so run backups in
quiet hours.

**Uploads are incremental**, on every disk: each file is stored once as `backups/blobs/<sha256>`
and a run only sends the files no kept backup has yet. `backup-….json` beside each archive lists
the blobs it needs; pruning or deleting an archive deletes the blobs no other archive needs. Every
backup still restores on its own, and **Download** builds a self-contained zip with the uploads
inside.

**Google Drive** (the aaPanel way). Google requires every app that reaches Drive to have its own
OAuth client, and its name is what Google's sign-in page shows. The starter kit ships none: as
the developer of your app, make one once (free, about 5 minutes) with the app owner's Google
account:

1. [Create a project](https://console.cloud.google.com/projectcreate) in the Google Cloud Console.
2. [Enable the Google Drive API](https://console.cloud.google.com/apis/library/drive.googleapis.com).
3. [Branding](https://console.cloud.google.com/auth/branding): *Get started*, the app name users
   will see, a support email, Audience *External*, a contact email, *Create*. Leave *App domain*
   and *Authorized domains* empty (localhost is refused there and none is needed).
4. [Audience](https://console.cloud.google.com/auth/audience): *Publish app* so the status is
   *In production* (in *Testing* the connection drops every 7 days). The `drive.file` scope
   (only the files the app makes) needs no Google verification.
5. [Create a client](https://console.cloud.google.com/auth/clients/create) of type **Desktop app**
   (no redirect URI needed).
6. Put its Client ID and secret in `.env` as `GDRIVE_CLIENT_ID` / `GDRIVE_CLIENT_SECRET` (or
   build them in with `-ldflags "-X goravel/app/services.GDriveClientID=… -X
   goravel/app/services.GDriveClientSecret=…"`). An installation can also save its own client in
   the Backup settings, which shows these same steps.

Every installation of your app then only clicks **Connect Google Drive**: it opens Google's
sign-in in a new tab; pick the account, allow access, copy the `http://127.0.0.1/?state=…&code=…` address Google lands on (the page does not
load) and paste it back, then **Confirm**. The app makes a `<app name>_backup` folder in My Drive
and switches backups on with Google Drive as their disk. The token and folder live in the
settings table (encrypted with `APP_KEY`), so the connection moves with the database.

**`APP_KEY` is not in the archive.** 2FA secrets, KYC photos and stored keys are encrypted with
it: keep it in a password manager, apart from the backups, and restore with the same key.

```bash
# a backup on the backup disk, or a downloaded .zip
./server artisan app:restore backup-20261202-023000.zip
./server artisan app:restore /path/to/backup-20261202-023000.zip --force   # no prompt
```

`app:restore` runs the migrations, then replaces every row in one transaction (a failure leaves
the database as it was) and writes the uploads back to the uploads disk — from the zip when it
carries them (a download), else from the blobs on the backup disk (checked before anything is
replaced). Stop every app server first: running servers announce themselves in the database, and
`app:restore` refuses while any is up (one that died stops counting within 90 seconds;
`--while-running` overrides). Start the app again afterwards.

## License

MIT — see [`LICENSE`](./LICENSE).
