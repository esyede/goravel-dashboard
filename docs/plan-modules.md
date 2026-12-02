# Plan: per-feature settings on Settings › Features

Status: **done** 2026-12-02 on branch `feat/feature-settings` (see PRD
deviation log).

## Goal

Each feature keeps its on/off switch on **Settings › Features** and gains
its own settings there, editable from the admin panel without restarting
or rebuilding. No plugin system (no module pages, dependencies,
install/uninstall); features stay where they are in the code.

## UI

- Settings › Features keeps its grouped cards. A feature that has
  settings shows a **Settings** button next to its switch; it opens a
  compact modal with that feature's fields (same modal style as the
  payment channel editor).
- The switch still saves on its own; settings save from the modal.
- Fields disabled while the feature is off? No: settings stay editable so
  a feature can be configured before it is switched on.

## Shape in code

Feature specs in `app/services/features.go` gain a settings list; the
modal is rendered from it (no template per feature):

```go
{Key: FeatureNews, Group: "content", Settings: []SettingField{
    {Key: "news.dashboard_count", Kind: Int, Default: "4", Min: 1, Max: 12},
}},
{Key: FeatureBilling, Group: "team", Off: true, Settings: []SettingField{
    {Key: "billing.trial_days", Kind: Int, Default: "14", Min: 0, Max: 90},
    {Key: "tripay.api_key", Kind: Secret, Env: "TRIPAY_API_KEY"},
}},
```

Values go through the existing settings service (`settings` table,
cached, cache cleared on save).

## Settings rules

- Field kinds: string, int (min/max), bool, select, secret.
- **Secret** fields: encrypted at rest with `APP_KEY` (`facades.Crypt`),
  write-only in the UI (shows `••••1a2b`), every change in the activity
  log (without the value).
- Read order: **database → `.env` fallback → default** (shipped rule; the
  plan's "`.env` if set, field locked" was superseded on 2026-12-02 —
  "database first, env minimal", see the PRD deviation log).
- "Test connection" where a feature has one (TriPay).
- Stays in `.env` only: `APP_KEY`, database connection, `JWT_SECRET`.
- Changing `APP_KEY` makes stored secrets unreadable; they must be entered
  again (document this).

## Candidate settings per feature

| Feature | Settings |
|---|---|
| Billing | trial / grace / renewal days (move from the Plans page); TriPay mode, merchant code, API key (secret), private key (secret) |
| Invitations | invite limit per team, invitation expiry |
| News | items on the member dashboard |
| Banners | slides on the member dashboard |
| API | max token lifetime |
| Devices | device limit |
| KYC | max upload size |
| Notifications | retention days |

Mail (SMTP) and retention (prune) have no feature switch: they go to
**Settings › System** (`/admin/settings`) as two new cards, with the same
rules (SMTP password is a secret; `.env` is only a fallback; "Send test email"
button; the mailer is rebuilt on save so no restart is needed). Mail delivery
picks a driver (`mail.driver`): `dev` stores `storage/mail/*.html` (the
default outside production since 2026-12-03), `smtp` delivers.

## Sidebar: Logs below Settings (done 2026-12-01)

```
Settings
├─ System
└─ Features
Logs
├─ Activity log
└─ Server logs   (only when the log viewer is on)
```

## Steps

1. ~~Settings field registry on feature specs + secret encryption + `.env`
   override.~~ Done.
2. ~~Settings modal on Settings › Features.~~ Done.
3. ~~Move existing settings (billing rules, limits) into their features;
   add the new ones above.~~ Done.
4. ~~Tests: validation (min/max, select), secrets stored encrypted and never
   rendered back, `.env` wins, cache cleared on save.~~ Done
   (`tests/feature/feature_settings_test.go`).
5. ~~Settings › System: Mail (SMTP) and Retention cards.~~ Done.
6. ~~Sidebar: Logs group below Settings.~~ Done 2026-12-01.
7. ~~PRD log, full QA.~~ Done.

Estimate: ±3 hours.
