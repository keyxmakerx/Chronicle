# Chronicle Operator Scripts

Shell scripts the person who runs a server uses, and that the admin Backups and
Restore pages call. How to use them, with cron and offsite copies, is in
`docs/deployment.md` §8 and §9.

| Script | What it does |
|---|---|
| `backup.sh` | Saves the database, the uploaded files and, if it can, Redis to `BACKUP_DIR`, with a manifest of SHA-256 sums. Deletes its own files older than `BACKUP_RETENTION_DAYS`. `--check` tests the setup and writes nothing. |
| `restore.sh` | Puts back one set, named by its manifest. Refuses while Chronicle runs, when a checksum is wrong, or over a database with tables unless `--force`. Saves the current database first. |

Both print `KEY=value` lines and end with `BACKUP=ok` or `RESTORE=ok`, or with
`failed reason=…`. The admin pages read those lines, so keep their form.

## Exit codes

| Code | Meaning |
|---|---|
| 0 | Success |
| 1 | Wrong use: bad arguments or a missing setting |
| 2 | Not possible now: database unreachable, target not empty, server still running |
| 3 | A tool failed: mysqldump, tar, gzip |

## Running them

In the container, which has the tools, the volume and the settings:

```sh
docker compose exec -T chronicle /app/scripts/backup.sh
```

On a machine without Docker, `mysqldump`, `mysql`, `tar`, `gzip` and `sha256sum`
must be on the `PATH`:

```sh
DB_HOST=...:3306 DB_USER=... DB_PASSWORD=... DB_NAME=chronicle \
  MEDIA_PATH=/var/lib/chronicle/media BACKUP_DIR=/var/backups/chronicle \
  ./scripts/backup.sh
```

## Changing them

- POSIX `sh` only. The image is Alpine, where `/bin/sh` is BusyBox `ash`. That also means BusyBox `date`, `sed` and `awk`.
- `set -eu` at the top. There is no `pipefail` in POSIX, so do not hide a failing command behind a pipe.
- Use only flags MariaDB's own client knows. The image has `mariadb-client`, not MySQL's.
- Quote every variable, and run `shellcheck`.
- `tools/test-restore-script.sh` tests `restore.sh` and is part of `make verify`.
