# Deployment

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
docker build --build-arg VERSION=$(git describe --tags --always) -t goravel-dashboard .
docker run --rm --env-file prod.env -v app-storage:/app/storage goravel-dashboard artisan migrate
docker run -d --env-file prod.env -v app-storage:/app/storage -p 3000:3000 --stop-timeout 75 goravel-dashboard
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

## Optional variables

Mail, display timezone, retention, Turnstile, TriPay and the backup disk are
saved in Admin → Settings and have no variable. These are read when set and
are not in `.env.example`:

| Variable | Default | Purpose |
| --- | --- | --- |
| `APP_LOCALE` | `en` | Locale of guests and new accounts until Settings › System sets one |
| `TRIPAY_BASE_URL` | by mode | Points TriPay calls at a mock |

## Access logs and payment recovery

Configure the load balancer and reverse proxy to redact token-bearing paths, including
member and admin magic links, invitations and device revocation links. Access and error logs
should omit bearer headers, cookies and query strings. Keep `APP_DEBUG=false` on public
instances. Go's framework request logger prints the full path when debug mode is enabled.

A payment attempt with an uncertain gateway response keeps its merchant reference. A retry and
the billing scheduler look up that reference in TriPay. An empty lookup leaves the attempt
pending. Check the merchant dashboard by that exact reference before resolving the invoice
manually, especially if a transaction might still be payable. Keep the billing scheduler
running so pending lookups and receipt emails can be retried.

## Email and spam

The login form only sends to existing accounts. Registration sends a
confirmation link, or a sign-in link if the address already has an account.
Admin → Settings → Login protection controls the per-address and per-IP
request limits for both forms. Each form uses separate counters and a
separate email budget. The defaults are 1,000 login emails and 250
registration emails per UTC day. Requests that fail the form checks and
login requests for unknown addresses do not spend an email slot.

- Turn on Turnstile (Admin → Settings → Features), configure both
  production keys and restrict the widget to the production hostname.
  Confirm that the server rejects a request without a valid token.
- Share the cache across replicas and configure trusted proxies to pass
  the actual visitor IP. The application keeps its address/IP limits and
  email budgets even when you add edge protection.
- If the public hostname is proxied through Cloudflare, configure separate
  [WAF rate limiting rules](https://developers.cloudflare.com/waf/rate-limiting-rules/)
  for `/login/magic-link` and `/register` when your plan allows it.
  Restrict them to POST if available. Tune the thresholds against normal
  traffic, including users sharing one public IP.
- Adjust the two email budgets for normal traffic. An exhausted budget
  only pauses that form until 00:00 UTC. The admin dashboard and activity
  log show the affected form. The application allows requests if the
  budget counter is unavailable, so set a send-volume or spending alert
  with your email provider and monitor cache errors.
- Send through a transactional mail service from a subdomain of its own
  (for example `mail.your-domain.example`) with SPF, DKIM and DMARC set, so
  abuse of the forms cannot hurt the reputation of the main domain.
- Only addresses the SMTP server refuses outright are suppressed. Bounces and complaints the
  service reports later reach the app only through that service's webhook: point it at a small
  handler that calls `services.NewMailSuppressionService().Add`, so those addresses get no more
  mail. Admins see and lift them from the "Suppressed addresses" link on the Login protection card.

## Platform operators and audit

Run migrations from the new release before starting its web processes. Review existing operator access after migration.
Existing accounts and `admin:create` without a role start with platform access.
Use the deployment console to assign the smallest role needed.

| Role | Panel access |
| --- | --- |
| platform | Full platform administration, including impersonation, configuration and MCP |
| kyc | Review KYC submissions and open their documents |
| billing | View invoices and perform invoice operations |
| backup | List, run and download backups |

To create or reassign an operator:

```sh
./server artisan admin:create reviewer@example.com "KYC Reviewer" --role=kyc
./server artisan admin:role operator@example.com backup
```

Role changes are checked on subsequent requests and revoke the operator's MCP tokens.
Keep at least one platform operator for provisioning and recovery. Enable the relevant panel
feature for each scoped role before handing over the account.

`ADMIN_REQUIRE_MFA` is on when `APP_ENV=production` and off elsewhere unless set, so local
development signs in with the magic link alone. Before deploying to production, have existing
platform operators enroll in TOTP, store recovery codes securely and verify a fresh sign-in;
an operator who has not enrolled is sent to setup on their next panel request. Setting
`ADMIN_REQUIRE_MFA=false` in production turns it off and logs a preflight warning. This deployment setting
requires operator enrollment independently of the general 2FA switch and prevents removal of
operator TOTP while enabled. Existing enrolled operators still complete the normal login
challenge. Verify that an unenrolled operator is redirected to setup and that a protected panel
page becomes reachable after enrollment. Coordinate new operator enrollment with the account owner
using a verified mailbox. Review or revoke pre-existing MCP credentials during rollout because the
MCP endpoint authenticates bearer tokens issued through the panel.

For off-host audit retention, set `AUDIT_LOG_EXPORT=true`. Use `LOG_STDOUT=true` and
`LOG_LEVEL=info` or more verbose. Collect log messages beginning with `audit.event` and decode
the JSON object that follows.
Forward only the resulting event objects. Include service and deployment identifiers at the
collector so IDs scoped to different databases remain distinguishable. The export includes
action, time, actor, team and subject identifiers when available, and the local activity ID when
the database insert succeeded. Operator provisioning, role changes, and completed restores made through the CLI also
emit events. Correlate these console events with your shell or deployment audit logs for operator identity. The export excludes free-form activity properties and request headers.

Run the collector with a persistent buffer and its own credentials. Route events over TLS to a
destination with append-only ingestion and retention managed separately from the app. Give the
app and collector writer no permission to rewrite or delete stored events. Configure alerts for
collector failures or missing ingestion. To validate, change a disposable operator's role and
check that the destination records its ID and new role. Then test a panel action and trace its
actor and subject IDs. Local activity pruning still follows the activity-log retention in Settings › System › Retention. Set the
destination's retention for your investigation and privacy requirements. Log forwarding depends on
the deployed collector and storage policy.

## MCP SQL access

An MCP token created with **Allow read-only SQL** also gets `describe_tables` and `sql_query`. Other tokens
keep the fixed lookups only. A query must be one SELECT (CTEs, joins and aggregates are fine) that the
database's own parser can read (libpg_query for Postgres, the TiDB parser for MySQL and MariaDB, rqlite's
for SQLite). It may call only common functions, and it may not use variables (or, on MySQL and MariaDB, `/*`) or name a secret column
(token hashes, 2FA secrets, payloads, payment codes) or the `sessions` and `cache` tables. It runs in a
read-only transaction that is always rolled back, so the database itself refuses writes. Queries stop
after 5 seconds and return at most 500 rows. The first query after a start takes about half a second
longer on Postgres while its parser loads.

In the results, secret values read `[hidden]`. Names, email addresses, phone numbers and IP addresses
come back masked, including inside JSON columns. Masking keys on column names, so `plans.name` is masked
too; query `code` instead. A name, phone, email or IP column may appear in the SELECT list as
itself, or under an alias of that kind (`lower(name) AS name`), so that it stays masked. Every query is
written to the audit log with the token that sent it.

---

[← Back to README](../README.md)
