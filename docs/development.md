# Development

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
| Applications | register in `app/services/applications.go`, guard routes with `middleware.TeamApp` (see [Module Plan](plan-modules.md#applications)) |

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
the code. Removing a passkey takes a current code too. Recovery codes stay the fallback, and turning
2FA off removes the passkeys. Browsers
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
| `artisan reminders:send` | send the reminders whose time has come (runs every minute) |
| `artisan tasks:notify-due` | tell assignees about tasks due today or overdue, once per task (runs every 5 minutes) |

(prefix with `go run .` in development, `./bin/server-linux-<arch>` in production)

---

[← Back to README](../README.md)
