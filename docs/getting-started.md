# Getting Started

## Requirements

Go 1.27+ · no database to install: development runs on SQLite (`go run . artisan serve`);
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

---

[← Back to README](../README.md)
