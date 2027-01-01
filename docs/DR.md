# Charon Disaster Recovery Runbook

This runbook covers recovery procedures for Charon in production. Keep a printed
copy available; an operator who cannot log in to the platform still needs to be
able to execute these steps from raw database and filesystem access.

## Recovery Objectives

| Metric | Target  | Notes                                                       |
|--------|---------|-------------------------------------------------------------|
| RPO    | 1 hour  | PostgreSQL PITR + hourly logical dump of every database.    |
| RTO    | 2 hours | Restore databases, re-mount uploads volume, redeploy image. |

The WhatsApp session keys are in the `whatsmeow_*` tables of `DATABASE_URL`, not
in the application database. Without a backup of `DATABASE_URL` every account
needs a new QR scan. The keys work only while the paired device has not been
logged out. If the pair is lost, operators must re-scan QR codes — that is a
user-driven step, not a restore step.

## Backup Layers

1. **PostgreSQL logical dump** — `pg_dump` the three databases on `APP_DATABASE_URL`,
   `DATABASE_URL` (whatsmeow), and (when separate) `OUTBOX_DATABASE_URL` every
   hour. Example:

   ```bash
   pg_dump --format=custom --file="charon-app-$(date -u +%Y%m%dT%H%M%SZ).dump" \
       "$APP_DATABASE_URL"
   ```

2. **PostgreSQL physical backups** — if WAL archiving is enabled on the host,
   keep at least 72 hours of WAL plus one daily base backup to support
   point-in-time recovery.

3. **Uploads volume** — the `charon-uploads` volume of the production compose
   file, mounted at `/app/uploads`. Snapshot nightly; this holds avatars, system
   assets, and any files operators uploaded via the admin file manager.

4. **Environment** — `.env` is kept in the secret manager, not in the backup
   bundle. Losing it means entering the database URLs again, creating a new
   `WORKER_API_KEY` and a new `GEMINI_API_KEY`.

5. **API keys** — `api_keys.key_hash` is SHA-256 hashed in the DB. If all keys
   are lost, each user must create new ones on the Profile page or with
   `POST /api/api-keys` after login. An admin also creates the key for
   `WORKER_API_KEY`.

## Full Restore Procedure

Assumes a fresh Coolify environment or a fresh server with the production image
available.

1. Provision PostgreSQL. Restore the most recent logical dump:

   ```bash
   pg_restore --clean --if-exists --dbname="$APP_DATABASE_URL" charon-app-latest.dump
   pg_restore --clean --if-exists --dbname="$DATABASE_URL"     charon-wa-latest.dump
   ```

   If `OUTBOX_DATABASE_URL` is separate, restore it the same way.

   Before you go on, do [Checking Restored Outbox Messages](#checking-restored-outbox-messages).
   Step 4 also starts the worker, which sends every pending message at once.

2. Re-mount the uploads volume from the last nightly snapshot.

3. Populate `.env` from the secret manager. Confirm these settings explicitly:

   | Variable             | Required production value                          |
   |----------------------|----------------------------------------------------|
   | `CORS_ALLOW_ORIGINS` | Explicit list, no wildcards                        |
   | `COOKIE_SECURE`      | `true`                                             |
   | `BEHIND_PROXY`       | `true` when behind Coolify/nginx                   |
   | `BASEURL`            | Public host (without protocol)                     |
   | `DATABASE_URL`       | Includes `sslmode=require` in production           |
   | `WORKER_API_KEY`     | API key of an admin; the worker exits without it   |
   | `SESSION_EXPIRY`     | `168h` (sliding) — absolute cap is 30d, hard-coded |

4. Deploy the image and wait for `/health` to respond.

5. Revoke all existing sessions. Sessions do not survive the restore
   transparently — force a global logout so stale tokens are not honored:

   ```sql
   DELETE FROM sessions;
   ```

   Then restart the API. A WebSocket checks its login only when it opens, so an
   open one keeps receiving events until the restart.

   The dump also brings back every API key that was deleted after it was made. A
   key that was deleted because it leaked works again. The restored `audit_logs`
   does not show these deletions, because it ends at the dump. When the old
   database can still be read, look there for the action `api_key.delete`. List
   the keys, ask their owners, and delete each key that nobody claims:

   ```sql
   SELECT k.id, u.username, k.name, k.key_prefix, k.created_at, k.last_used_at
   FROM api_keys k JOIN users u ON u.id = k.user_id ORDER BY k.created_at;
   DELETE FROM api_keys WHERE id IN (...);
   ```

   When you cannot find out which keys were deleted, delete all of them as in
   [Session & API Key Revocation](#session--api-key-revocation).

6. Reset the admin password if the restore replayed a compromised hash:

   ```sql
   -- bcrypt cost 10 hash of the new password, generated out of band:
   UPDATE users SET password_hash = '<bcrypt-hash>' WHERE username = 'admin';
   -- Removes the login locks:
   DELETE FROM login_failures;
   ```

7. Ask each operator to re-scan the QR code of every instance that stays
   disconnected because WhatsApp rejects the restored device (WhatsApp security
   expires the pair aggressively if the server disappears for > 14 days).

## Session & API Key Revocation

These statements end new requests at once, but not the WebSockets that are
already open. Restart the API after them (`docker compose restart api`).

- **Session revocation (global):** `DELETE FROM sessions;`
- **Session revocation (per user):** `DELETE FROM sessions WHERE user_id = $1;`.
  The API does this itself, and also closes the WebSockets of the user, when an
  admin disables the user or changes the role.
- **API key revocation:** `DELETE FROM api_keys WHERE key_hash = $1;` where
  `key_hash = encode(sha256('raw_key_here'), 'hex')`. For a full reset, run
  `TRUNCATE api_keys;`. The worker then cannot send until an admin creates a new
  key, sets it as `WORKER_API_KEY` and recreates the worker container.

## Login When the SSO Provider Fails

An admin can always sign in with a password. When no admin has one, because SSO
created the account, run these statements on the app database. They hold at once.

```sql
-- Lets every account with a password sign in with it again:
UPDATE system_settings SET value = jsonb_set(value, '{enabled}', 'false') WHERE key = 'sso_config';
-- Gives an admin a password. Create the bcrypt hash out of band:
UPDATE users SET auth_provider = 'local', password_hash = '<bcrypt-hash>' WHERE username = '<admin>';
```

## Partial Restores

- **Lost uploads only:** restore the nightly snapshot, restart the app (avatar
  URLs resolve immediately; missing files fall back to 404 until re-uploaded).
- **Lost outbox only:** stop the worker first (`docker compose stop worker`).
  Restore the `outbox` and `outbox_worker_config` tables from a logical dump.
  Leave `api_keys` alone: the outbox does not need it, and the dump would make
  deleted keys valid again. Do [Checking Restored Outbox Messages](#checking-restored-outbox-messages),
  then start the worker (`docker compose start worker`). It returns a
  row that is still in status 3 to the queue 10 minutes after it was claimed.
- **Corrupted `instances` table:** follow
  [Restoring the Instances Table](#restoring-the-instances-table). Never restore
  or empty this table alone.

## Restoring the Instances Table

Each row of `user_instances` gives a user access to an instance and references
`instances`. `pg_restore --clean --table=instances` therefore fails, and a
`DELETE` or a `TRUNCATE ... CASCADE` on `instances` also removes the access of
every user. Users then get 403, and their outbox workers find no account to send
from.

These steps replace the instances and keep the current access rows. They change
nothing when one of them fails.

```bash
docker compose stop worker api
pg_restore --data-only --table=instances --file=instances.sql charon-app-latest.dump
psql "$APP_DATABASE_URL" --set=ON_ERROR_STOP=1 --single-transaction <<'SQL'
CREATE TEMP TABLE kept_access AS TABLE public.user_instances;
TRUNCATE public.instances, public.user_instances;
\i instances.sql
INSERT INTO public.user_instances
SELECT * FROM kept_access
WHERE instance_id IN (SELECT instance_id FROM public.instances);
SELECT (SELECT count(*) FROM public.instances)      AS instances,
       (SELECT count(*) FROM public.user_instances) AS access_rows,
       (SELECT count(*) FROM kept_access)           AS access_rows_before;
SQL
docker compose start api worker
```

Compare the counts at the end. `access_rows` is lower than `access_rows_before`
only when an instance was created after the dump, because the dump does not hold
it. An admin must create such an instance again and assign it. An instance that
was deleted after the dump comes back, so delete it again.

When the access rows are lost too, take both tables from the dump. Add
`--table=user_instances` to `pg_restore` and leave out the `CREATE TEMP TABLE`,
the `INSERT` and the last count. Access that was removed after the dump comes
back, so check the assignments on the Users page. The restore stops when a user
with access was deleted after the dump.

`is_connected` shows old values until each WhatsApp account reconnects.

## Checking Restored Outbox Messages

A dump holds the messages that were waiting when it was made. Most of them were
sent between the dump and the failure, but the restored rows do not show it. The
worker has no age limit and would send them a second time. Keep the worker
stopped until this check is done.

Run the statements against `OUTBOX_DATABASE_URL`, or against `APP_DATABASE_URL`
when the outbox has no database of its own. List the messages that the worker
would send. Status 0 is pending. Status 3 was being sent, and the worker returns
it to 0:

```sql
SELECT id_outbox, client_id, application, destination, status, insertDateTime
FROM outbox WHERE status IN (0, 3) ORDER BY insertDateTime;
```

Compare them with the sent messages in the WhatsApp accounts, or ask the owners
of the campaigns. Set every message that must not go out again to status 2
(failed). This statement does it for all messages from before the failure. To
keep some of them, add their IDs with `AND id_outbox NOT IN (...)`:

```sql
UPDATE outbox
SET status = 2, msg_error = 'Not sent again after a restore', claimed_at = NULL
WHERE status IN (0, 3) AND insertDateTime < '<time of the failure, with time zone>';
```

When you cannot find out whether a message was sent, set it to 2. A missing
message can be queued again, but a message that arrived twice cannot be taken
back.

`webhook_deliveries` in `APP_DATABASE_URL` holds the webhook messages that were
not delivered yet when the dump was made. Charon sends them after the start. Each
has an ID that the receiver can check, so sending one again does no harm. To
drop them, run `DELETE FROM webhook_deliveries;` before you start the API.

## Rolling Back the Phone Number Backfill

The one-time phone normalisation (`phone_backfill_v1`) records the old and new
value of every row it rewrote in `phone_backfill_backup_v1`. The table lives in
each pool it touched, so run the statements for `outbox` against
`OUTBOX_DATABASE_URL` when that points at a separate database.

Inspect first:

```sql
SELECT table_name, count(*) FROM phone_backfill_backup_v1 GROUP BY 1;
```

Restore, one statement per table. The `AND` guard leaves any row that was
changed again after the backfill alone:

```sql
UPDATE instances t SET phone_number = b.old_value
FROM phone_backfill_backup_v1 b
WHERE b.table_name = 'instances' AND t.id::text = b.row_id
  AND t.phone_number = b.new_value;

UPDATE warming_rooms t SET whitelisted_number = b.old_value
FROM phone_backfill_backup_v1 b
WHERE b.table_name = 'warming_rooms' AND t.id::text = b.row_id
  AND t.whitelisted_number = b.new_value;

UPDATE outbox t SET destination = b.old_value
FROM phone_backfill_backup_v1 b
WHERE b.table_name = 'outbox' AND t.id_outbox::text = b.row_id
  AND t.destination = b.new_value;
```

Then clear the marker, so a later startup can run the backfill again:

```sql
DELETE FROM system_settings WHERE key = 'phone_backfill_v1';
```

Rolling back the data without also rolling back the application leaves the
stored numbers in a shape the current code does not write. Do it only together
with a deploy of the previous release.

## Post-Restore Validation

1. `curl -H "Cookie: session=<admin-session>" "https://$BASEURL/api/admin/stats"`
   returns non-zero instance counts.
2. `SELECT COUNT(*) FROM sessions;` returns 0.
3. The outbox worker log shows `Worker Blast Outbox Manager started` and no
   `Reaper error`. The reaper logs nothing when it finds no stale rows.
4. Webhook receiver logs show HMAC verification successes after the first
   incoming message (if webhooks are configured).
5. Coolify health check on `/health` returns 200 for 5 consecutive minutes.

## Known Limitations

- No automated failover. Restore is manual.
- WhatsApp session keys (`whatsmeow_*` tables of `DATABASE_URL`) are stored
  unencrypted in PostgreSQL. Anyone who can read the backup file can impersonate
  every paired WhatsApp device. Encrypt the backup artifacts at rest.
- `admin/admin123` seeded on first startup. The restore must not be used to
  re-introduce the default — step 6 above is mandatory.
