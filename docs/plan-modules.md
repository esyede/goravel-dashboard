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
    {Key: "tripay.api_key", Kind: Secret},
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

## Applications

Applications are optional tools each team switches on for itself (Notes,
Tasks and Reminders ship as samples). They live in `services.Apps`
(`app/services/applications.go`), next to the code that uses them. An app
works for a team only when all three of these hold:

1. **The admin offers it.** The switch on Admin › Settings › Applications is
   the `apps.<key>` setting, and every app starts as offered. Withdrawing an
   app hides it from every team at once, but keeps its data and the teams'
   choices.
2. **The team's plan allows it.** This is the capability `app_<key>` in
   `TeamCapabilities`.
3. **The team switched it on.** That is a row in `team_apps`. The owner and
   admins do this from the team's Apps page. Switching an app off keeps its
   data.

```go
{Key: AppNotes, Icon: "sticky-note", Limit: LimitNotes, Settings: []SettingField{
	{Key: "limits.notes", Kind: KindInt, Default: "200", Min: 1, Max: 100000},
}},
```

The app's settings go in the Settings modal beside its switch, the same way
a feature's do. `Limit` names the plan limit that the app's rows count
against.

An app's routes sit behind `middleware.TeamApp(key)` after `TeamAccess`: 403
to someone outside the team, 404 when the app does not work for the team.
Scheduled work checks `services.AppEnabled` for each team, so a disabled app
sends nothing.

**Adding an app:**

1. Add an `AppSpec` to `Apps` with its `Limit…` constant.
2. Add `app_<key>` to `TeamCapabilities` and the limit to `PlanLimitKeys`.
3. Add a migration with a cascading `team_id`, a model in `app/models/apps.go`,
   a service, a controller, routes under `/teams/{team}/<key>` (and in
   `PRD.md` §6).
4. Add strings to `lang/{en,id}/apps.json`: `apps.<key>.name`,
   `.description` and `.points.one|two|three`.
5. Add the plan form labels (`billing.allows.app_<key>`,
   `billing.admin.limit_<key>`) and the settings field label in `ui.json`.
6. Write a feature test covering:
   - the switch, the plan and the team toggle;
   - the limit;
   - who may write.
