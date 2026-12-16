# Backups and Restore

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

**Archives are encrypted and authenticated at rest.** The zip is sealed before it leaves the
server (AES-256-GCM in 64 KiB chunks, with a key derived from `APP_KEY`), so whoever can read the
bucket or folder sees no data, and whoever can write to it cannot edit an archive (say, add an
admin): `app:restore` refuses an archive that was changed, cut short or sealed with another key,
before it touches a single row. The stored `backup-….zip` is therefore not a zip you can open: a
raw copy from the bucket goes through `app:restore` (or **Download** in the panel, which opens it
and serves a normal zip). The `backup-….json` blob indexes and the upload blobs are not
encrypted (KYC photos already are; the restore checks every blob against the sealed manifest).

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

**`APP_KEY` is not in the archive, and losing it loses the backups.** The archives themselves,
2FA secrets, KYC photos and stored keys are all encrypted with it: keep it in a password
manager, apart from the backups, and restore with the same key. After `app:rotate-key`, archives
made before the rotation still open while `OLD_APP_KEY` holds the previous key.

```bash
# a backup on the backup disk, or a raw copy of one
./server artisan app:restore backup-20261202-023000.zip
./server artisan app:restore /path/to/backup-20261202-023000.zip --force   # no prompt
# a plain zip (a download from the panel, or a backup made before encryption)
./server artisan app:restore /path/to/download.zip --allow-unencrypted
```

A plain zip carries no proof that nobody edited it, so `app:restore` refuses one unless
`--allow-unencrypted` is given: only pass it for a file you kept safe yourself.

Stop all web processes, workers and schedulers before restoring. The command verifies and
writes missing uploads to the target before replacing application rows in one database
transaction. It refuses an incomplete archive or an existing upload with the same key and
different contents. If a write fails, the database remains on its previous snapshot. Any
uploads already staged can be reused on retry. For production recovery, use a separate
database and uploads store, run the drill checks, then switch traffic to the verified target.

Restore invalidates existing browser sessions and discards magic links, API tokens and MCP
tokens, including entries in older archives. Sign in again and reissue integration tokens
before reopening access. The databases still restore account, membership and MFA data from the
snapshot. Keep the old deployment offline during the switch.

The command normally refuses while app servers are still reporting heartbeats. A stopped
process can take up to 90 seconds to disappear from the check. Keep the override for deliberate
offline recovery when the heartbeat is stale.

## Health checks and restore drills

Enable Backup and Admin Alerts to receive a dashboard and email alert when the most recent run
failed or missed uploads, the latest complete archive is missing, or the last complete snapshot
is older than `BACKUP_MAX_AGE_HOURS` (default 30). The health record lives in the database so
web and scheduler processes share it. A deployment starts reporting a healthy backup after its
first complete run on this version. Choose the maximum age against your schedule and RPO.

```sh
./server artisan backup:check
```

Run this command from an independent monitoring schedule with the deployment's database and
backup-disk configuration. Alert on a nonzero exit, timeout, or missing check result. For an
acceptance check in staging, run a complete backup, confirm a healthy result, then check again
after making the archive unavailable. Also check that stopping the scheduler eventually alerts
through the age threshold. The check uses backup metadata and archive presence. The restore drill
verifies the archive and uploads end to end.

Record a recovery point objective (RPO) and recovery time objective (RTO) for the service before
the drill. As an example, a 24-hour RPO limits acceptable data loss to 24 hours and a two-hour RTO
limits recovery time to two hours. Pick a recurring calendar slot and repeat after changing the
database engine, backup storage, or key management.

1. Record the simulated outage time. Provision a disposable environment with a separate database,
   upload storage, and cache. Stop its app processes and workers. Isolate mail and payment
   delivery. Give the drill environment access to a read-only copy of the production archive and
   its referenced blobs, plus the correct recovery key.
2. Record the start time for recovery. Run migrations in the drill environment, then run
   `./server artisan app:restore /path/to/archive.zip --force` there. Configure the
   drill backup disk to read the archive's companion blobs if the archive stores files separately.
3. Start only the drill web instance. Check `/ready`, a login flow, a representative record from
   more than one tenant, and an uploaded file. Confirm a tenant account cannot access another
   tenant's records. Keep outbound integrations isolated.
4. Confirm the restore reported success. Compare the outage time with the recovered snapshot time for the measured recovery point.
   Compare start time with the time the app passed the checks for the measured recovery time.
   Record archive ID, timings, data checks, and failures. Investigate missed targets and repeat
   the drill after correcting the cause.


---

[← Back to README](../README.md)
