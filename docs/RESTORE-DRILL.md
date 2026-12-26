# Restore Drill

Proves the newest backup restores, without touching the live database.

```sh
./tools/restore-drill.sh
```

Run it from the folder that holds `docker-compose.yml`, with Chronicle running.
It:

1. Finds the newest backup in the `chronicle` container's `/app/data/backups`
   (the place `make backup-list` lists).
2. Starts a throwaway MariaDB container from the image `docker-compose.yml`
   names. It never uses `chronicle-db`, a host port, or the live network or
   volume.
3. Loads the dump into it.
4. Checks: the dump is complete (it ends with its closing line);
   `schema_migrations` is present, not dirty, and not newer than the checkout's
   newest migration; `users`, `campaigns` and `entities` exist; no `entities`
   row points at a missing campaign. It prints the row counts and notes any
   empty table, which is normal on a new server.
5. Prints `RESTORE DRILL: PASS` or `RESTORE DRILL: FAIL: <why>`.
6. Removes the container on pass, fail or Ctrl-C.

Run it monthly and before every upgrade.

PASS means the dump is complete and loads, its version is sane, the main tables
exist and pages still belong to campaigns. Compare the printed row counts with
your site. It does not check the uploaded files, Redis, or
whether one campaign's data is right.

## On FAIL

| Reason | Meaning | Action |
|---|---|---|
| `no backups found in /app/data/backups` | `make backup` never ran, or `chronicle` is down | `make backup`; check `docker compose ps` |
| `schema_migrations.dirty=1` | The backup was made halfway through an update | Use another backup, or run `make backup` once the live database is healthy |
| `is newer than any migration this checkout knows about` | The files here are older than the running version | `git pull`, then run the drill again |
| `dump is incomplete` | The backup stopped part way | Check free disk space and the cron log, then `make backup` |
| `entities row(s) reference a non-existent campaign_id` | Pages without a campaign | Do not trust this backup; find an earlier one |
| `sha256 mismatch` | Incomplete copy | Re-copy, or `make backup` |
| `docker-compose.yml not found` / `docker daemon not reachable` | Wrong directory, or Docker not running | `cd` to the deployment directory; check `docker info` |

Investigate before cron rotates the evidence away: backups are kept for
`BACKUP_RETENTION_DAYS` (default 7, `docs/deployment.md` §8).

## Not covered

- **Uploaded files:** `tar -tzf chronicle_media_<TS>.tar.gz | head` lists them.
- **Signing secret and extensions:** `tar -tzf chronicle_extras_<TS>.tar.gz` lists them.
- **Redis:** holds sign-ins and short-lived data only. Losing it means everyone
  signs in again (`docs/deployment.md` §3).
- **Application correctness:** see "Verifying a restore" in `docs/deployment.md` §9.

## A specific backup

`--file` takes a file on the host, so copy the backup out of the container first.
Keep both files together:

```sh
docker compose cp chronicle:/app/data/backups/chronicle_manifest_<TS>.txt .
docker compose cp chronicle:/app/data/backups/chronicle_db_<TS>.sql.gz .
./tools/restore-drill.sh --file chronicle_manifest_<TS>.txt
```

With a manifest the dump's checksum is tested. A plain `.sql` or `.sql.gz` is
loaded without that test.

## Restoring for real

Follow `docs/deployment.md` §9, from the admin page or by hand. It closes the site
and replaces the live database. Run the drill on the same backup first.
