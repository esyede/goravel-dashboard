# Plan: modules like WordPress plugins

Status: **planned**, starts 2026-12-02 on branch `feat/modules` (not on `main`).

## Goal

Every feature becomes a module with its own on/off switch and its own
settings page, editable from the admin panel without restarting or
rebuilding — like WordPress plugins.

## What is the same as WordPress

- **Admin › Modules** lists every module: name, description, version,
  status, **Activate / Deactivate**, and a **Settings** link.
- Each module has its own settings page, built from the module's settings
  schema (no template per module).
- A deactivated module is gone everywhere: menu items, routes (404),
  dashboard widgets, scheduled jobs, notifications.
- Dependencies: a module can require another (e.g. *TriPay* requires
  *Billing*); a required module cannot be switched off while a dependent is
  active, and the page says why.
- Changes apply immediately (cache cleared on save), no restart.
- Deactivating keeps the module's tables and data; a separate **Delete
  data** action (with confirmation) removes them.

## What is different (single binary)

A module's code is compiled into the binary. Adding a **new** module means:
add a folder, add one import line, rebuild. Activating, deactivating and
configuring happen at runtime from the admin panel. Runtime upload of
plugin code (Go `plugin`, RPC processes) is out: not portable, fragile
across versions, and it breaks the single-binary requirement.

## Shape in code

One module = one folder that registers itself:

```go
// app/modules/news/module.go
func init() {
    modules.Register(modules.Module{
        Key: "news", Name: "News", Version: "1.0.0",
        Description: "Articles on the member dashboard",
        Requires:    []string{},
        Settings:    []modules.Field{{Key: "news.dashboard_count", Kind: modules.Int, Default: "4"}},
        Routes:      registerRoutes, // web + admin + api
        Menu:        []modules.MenuItem{{Area: modules.Admin, Group: "content", Label: "news.title", Href: "/admin/news"}},
        Migrations:  []schema.Migration{ /* ... */ },
        Schedule:    func(s modules.Schedule) { s.Command("news:notify").EveryMinute() },
        Widgets:     []modules.Widget{{Area: modules.MemberDashboard, Render: newsWidget}},
    })
}
```

## Settings rules

- Field kinds: string, int (min/max), bool, select, secret.
- **Secret** fields: encrypted at rest with `APP_KEY` (`facades.Crypt`),
  write-only in the UI (shows `••••1a2b`), password confirmation to change,
  every change in the activity log (without the value).
- Read order: **`.env` if set** (field shown locked, "managed by the
  environment") → database → default. Existing `.env` deployments keep
  working unchanged.
- "Test connection" / "Send test email" actions where a module has one.
- Stays in `.env` only: `APP_KEY`, database connection, `JWT_SECRET`.
- Changing `APP_KEY` makes stored secrets unreadable; they must be entered
  again (document this).

## Stages

| Stage | Scope | Estimate |
|---|---|---|
| 1 | Framework (`app/modules`: registry, dependencies, menu, routes, widgets, schedule, settings incl. encrypted secrets and `.env` override), **Admin › Modules** page, generated settings pages; Banners and News moved as the examples. **User reviews before stage 2.** | ±2–3 h |
| 2 | Move the rest: Billing, TriPay (own module, requires Billing), API, KYC, Devices, Invitations, Notifications, Email change, Data export, Account deletion, Impersonation, Log viewer. | ±3–4 h |
| 3 | Mail (SMTP, if confirmed — see open questions) and Retention (prune days) as settings; Settings › Features replaced by Modules; PRD log; full QA. | ±1–2 h |

## Tests to add

- Activate / deactivate: routes 404, menu items and widgets gone, jobs skip.
- Dependencies: cannot deactivate a required module; cannot activate one
  whose requirement is off.
- Secrets: stored encrypted, never rendered back, `.env` wins when set.
- Settings validation (min/max, select options) and cache invalidation.

## Open questions

- Mail (SMTP) settings in the database: proposed yes (most common change
  made without server access) — confirm at the start of stage 3.
