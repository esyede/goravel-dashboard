<h1 align="center">SaaS Starter Kit</h1>
<p align="center">
  <img src="https://github.com/esyede/goravel-starter-kit/actions/workflows/ci.yml/badge.svg" alt="build"/>
  <img src="https://img.shields.io/github/go-mod/go-version/esyede/goravel-starter-kit" alt="go"/>
  <img src="https://img.shields.io/github/languages/top/esyede/goravel-starter-kit" alt="language"/>
  <img src="https://img.shields.io/github/license/esyede/goravel-starter-kit" alt="license"/>
  <img src="https://img.shields.io/github/languages/code-size/esyede/goravel-starter-kit" alt="size"/>
  <img src="https://img.shields.io/badge/PRs-welcome-brightgreen.svg" alt="pulls"/>
</p>

## What is SaaS Starter Kit?

SaaS Starter Kit is a multi-tenant SaaS starter kit in Go, built on [Goravel](https://www.goravel.dev).
Its UI is server-rendered with templ on AdminLTE Lite, made interactive with htmx and Alpine.js,
with **no Node.js** anywhere: the whole app, assets included, ships as a single binary.
Start your next SaaS with teams, billing, an admin panel and an API already in place.

## Features

- **Authentication**: Passwordless magic links for members and admins, with separate member login and register forms, optional 2FA (TOTP and recovery codes) and passkeys.
- **Login Protection**: Rate limits, a daily mail cap, bot traps, MX check, mail suppression list and Cloudflare Turnstile.
- **Teams**: members switch between the teams they own or joined (how many they may start is an admin setting), roles (`admin` / `editor` / `viewer`), email and link invitations.
- **Content**: Dashboard banner carousel and news with drafts, scheduling and reader counts.
- **Account**: Profile, English and Indonesian, email change, notifications, devices, KYC, data export and account deletion.
- **Billing**: Optional paid plans with TriPay invoices (VA, QRIS, e-wallet, retail), trials, renewals and grace periods.
- **Admin Panel**: Users, teams, KYC review, content, plans and invoices, impersonation, activity and server logs, settings and feature switches.
- **Operations**: Backups to local disk, S3 or Google Drive, restore, key rotation, health probes.
- **REST API**: Read-only `/api/v1` with team-scoped Bearer tokens.

## System Requirements

- **Go**: 1.26 or newer
- **Database**: SQLite for development (nothing to install); MySQL/MariaDB, PostgreSQL or SQLite in production
- **Mail**: Nothing in development (every mail is saved as an HTML file in `storage/mail/`); SMTP in production
- **Optional**: [air](https://github.com/air-verse/air) for hot reload while coding

## Quick Start

```bash
go run . artisan serve      # sets up .env and SQLite, migrates, serves on http://localhost:3000
go run . artisan db:seed    # optional: 90 days of demo data
```

Sign in as `demo@saas.test`, or open `/admin` as `admin@saas.test`. The login link arrives as an HTML file in `storage/mail/`.

## Documentation

Every topic lives in the [`docs`](./docs) folder. The product spec, [`PRD.md`](./PRD.md), is the source of truth for routes, schema and rules.

| Group | Topics |
| --- | --- |
| **Getting Started** | [Installation & Demo Data](docs/getting-started.md) · [Development](docs/development.md) · [Testing](docs/testing.md) |
| **Operations** | [Deployment](docs/deployment.md) · [Backups & Restore](docs/backups.md) |
| **Reference** | [Product Spec](PRD.md) · [REST API](docs/api.md) · [Module Plan](docs/plan-modules.md) |

## Get Involved

Help shape SaaS Starter Kit! Submit pull requests to the [official repository](https://github.com/esyede/goravel-starter-kit)
or open an [issue](https://github.com/esyede/goravel-starter-kit/issues) to report a bug or suggest an idea.
A Rust port with the same features lives at [laravel-rust-dashboard](https://github.com/esyede/laravel-rust-dashboard).

## License

SaaS Starter Kit is released under the [MIT License](LICENSE). This means,
you can modify, redistribute, and use it for personal or commercial purposes, as long as the original attribution is included.
No warranties or liabilities are provided for any damages.
