# Chronicle Deployment Runbook

How to install, update, back up, restore and repair a Chronicle server.
Commands assume the Docker Compose install and run from the folder that holds
`docker-compose.yml`. `<TS>` in a file name is the time the file was made.

## Contents

1. [TL;DR](#1-tldr)
2. [System requirements](#2-system-requirements)
3. [Persistence inventory](#3-persistence-inventory)
4. [Install](#4-install)
5. [Configuration](#5-configuration)
6. [Upgrade / redeploy](#6-upgrade--redeploy)
7. [Rollback](#7-rollback)
8. [Backup procedure](#8-backup-procedure)
9. [Restore procedure](#9-restore-procedure)
10. [Troubleshooting common boot failures](#10-troubleshooting-common-boot-failures)
11. [Security checklist](#11-security-checklist)
12. [Out of scope](#12-out-of-scope)

---

## 1. TL;DR

```sh
git clone https://github.com/keyxmakerx/chronicle.git && cd chronicle
cp .env.example .env
# In .env set SECRET_KEY, DB_PASSWORD and MYSQL_ROOT_PASSWORD.
# Make each one with: openssl rand -base64 32
docker compose up -d
docker compose logs -f chronicle  # wait for "health check summary" with "failures":0
make backup-check                 # is everything a backup needs in place?
```

Open `http://localhost:8080` and register. The first person to register becomes
the site admin. Read §11 before the server is reachable from the internet. Turn on
the daily backup (§8), and once there is a campaign with pages and a calendar
event, prove that a backup restores: `./tools/restore-drill.sh`.

## 2. System requirements

- **Host:** Linux with Docker 24+ and Compose v2. Docker Desktop on macOS is fine for trying it out.
- **CPU and memory:** 1 vCPU and 1 GB at least; 2 GB for campaigns with many pictures.
- **Disk:** 5 GB at least. It grows with uploads, installed packages and backups.
- **Services:** MariaDB 10.11+ and Redis 7+. Both come with the compose file (`chronicle-db`, `chronicle-redis`).
- **Outbound network:** GitHub, to install and update packages and to look for a new Chronicle version once a day. Your mail server and sign-in provider, if you set them up.

## 3. Persistence inventory

Everything lives in `.env` and three Docker volumes: `chronicle-data`,
`chronicle-dbdata` and `chronicle-redisdata`. **Bold means back it up.**

| What | Where | Back up? | If lost |
|---|---|---|---|
| **The database** | volume `chronicle-dbdata` | **Yes** | Every campaign, page and account is gone. |
| **Uploaded files, avatars included** | `/app/data/media` | **Yes** | Pictures and sounds are missing everywhere. |
| Installed game systems and Foundry module | `/app/data/media/packages` | With the media | Install them again under Site admin > Game systems & modules. |
| Installed extensions | `/app/data/extensions` | In every backup | Install them again under Site admin > Extensions. |
| Signing secret, when Chronicle made its own | `/app/data/.signing-secret` | In every backup | Foundry install links stop working; make new ones. |
| **`.env`** (`SECRET_KEY`, passwords) | on the host | **Yes, stored apart from the backups** | See "What `SECRET_KEY` protects" in §5. |
| Backups | `/app/data/backups` | Copy them to another machine | No way back after a bad update. |
| Redis | volume `chronicle-redisdata` | Optional | Everyone signs in again. |

`/app/data` is the volume `chronicle-data`.

## 4. Install

### Docker Compose (primary path)

Follow §1; §5 explains every setting in `.env`. The server is ready when the log
shows `health check summary` with `"failures":0`. Warnings do not stop it; each
one says what to change. Register your account at once if others can reach the
server.

The compose file uses `mariadb:latest` and `redis:alpine`. Put exact version tags
there if those two should change only when you say so.

### Bare metal

Needs Go 1.27+, MariaDB 10.11+, Redis 7+, Tailwind and templ (see the
`Makefile`), and `mariadb-client` for backups. Not recommended for a live server.

### Cosmos Cloud

Import `docker-compose.yml`. It carries the `cosmos-stack` labels. Cosmos does
TLS and routing.

## 5. Configuration

Put a setting in `.env` and run `docker compose up -d`. Only the variables
`docker-compose.yml` lists reach the container. **Bold means you must set it on
a live server.** Write durations like `45s`, `5m` or `720h`. Most numbers and durations Chronicle
cannot read are ignored without a message, and the default is used.

| Setting | Default | What it does |
|---|---|---|
| `ENV` | `development`; compose: `production` | `production` refuses to start with a missing, short or example `SECRET_KEY`, or with `DB_PASSWORD` still `chronicle`. It also turns on the security warnings in the log. |
| `PORT` | `8080` | Leave it. To use another port, change the left side of `8080:8080` in `docker-compose.yml`. |
| **`BASE_URL`** | `http://localhost:8080` | The address players use, starting `https://`. Email links, Foundry and the sign-in provider use it. Register `BASE_URL` + `/login/oidc/callback` with that provider. |
| `LOG_LEVEL` | `info`; in development `debug` | `debug`, `info`, `warn` or `error`. Anything else is ignored with a warning in the log. |
| `DB_HOST` | `localhost:3306`; compose: `chronicle-db:3306` | Database address, `host:port`. |
| `DB_USER` | `chronicle` | |
| **`DB_PASSWORD`** | `chronicle` | The log warns about `chronicle`, `password`, `secret`, `changeme`, `root` and `admin`. |
| `DB_NAME` | `chronicle` | |
| `DB_TLS_MODE` | off | `skip-verify` for the bundled database, whose certificate is self-signed; `required` for a database on another host, with a certificate from a trusted authority; `preferred` uses TLS when offered. |
| `DATABASE_URL` | empty | Replaces all the `DB_*` values, for backups made by Chronicle too. The backup and restore scripts run by hand read only `DB_*`. Only for running the program yourself: compose does not pass it. Under compose, set `DB_HOST` and the others. |
| `DB_MAX_OPEN_CONNS` | `25` | |
| `DB_MAX_IDLE_CONNS` | `5` | |
| `DB_CONN_MAX_LIFETIME` | `5m` | |
| `REDIS_URL` | `redis://localhost:6379`; compose: `redis://chronicle-redis:6379` | |
| **`SECRET_KEY`** | none | At least 32 characters: `openssl rand -base64 32`. See "What `SECRET_KEY` protects" below. |
| `SESSION_TTL` | `720h` | How long a sign-in lasts. |
| `EXTENSIONS_PATH` | `./extensions`; image: `/app/data/extensions` | Installed extensions. Files in the older `/app/extensions` are used while the new folder is empty. |
| `MAX_UPLOAD_SIZE` | `10485760` | Bytes, digits only. Used only when the limit under Site admin > Storage & cleanup is 0 or cannot be read. Change that one instead. |
| `MEDIA_PATH` | `./data/media` | Uploaded files; `/app/data/media` in the container. |
| `MEDIA_SIGNING_SECRET` | made on first start | Signs picture links and Foundry install links. If you set it, use at least 32 random characters. Changing it breaks install links already given out. |
| `MEDIA_SIGNING_SECRET_FILE` | `./data/.signing-secret` | Where the secret Chronicle made is kept. |
| `MEDIA_SERVE_RATE_LIMIT` | `300` | Pictures one visitor may load per minute. Needs `TRUSTED_PROXY_CIDRS` to be right, or all visitors share it. |
| `TRUSTED_PROXY_CIDRS` | loopback and private ranges | Proxies whose visitor address is believed. Your value **replaces** the default. See "Client IP behind a reverse proxy". |
| `BACKUP_DIR` | `/app/data/backups` | Empty turns backups off, the one before an update included. |
| `BACKUP_RETENTION_DAYS` | `7` | Days `scripts/backup.sh` keeps its backups. Backups made before an update are kept 7 days whatever this says. |
| `BACKUP_REQUIRED` | on in production; compose: `1` | `1` stops the start when the backup before a database update fails. `0` lets it go on without one. |
| `BOOT_FAIL_BACKOFF` | `45s` | Pause before a failed start exits, so Docker does not restart it in a tight loop. |
| `BACKUP_SCRIPT_PATH` | `/app/scripts/backup.sh` | Used by the admin Backups page. |
| `RESTORE_SCRIPT_PATH` | `/app/scripts/restore.sh` | Used by the admin Restore page. |
| `CHRONICLE_VERSION` | set by the image | The version name on release builds, empty on others. Do not set it. |
| `GITHUB_TOKEN` | empty | Optional. Lets Chronicle ask GitHub for updates more often. |
| **`MYSQL_ROOT_PASSWORD`** | none | Root password of the bundled database. Compose refuses to start without it. Read only when the database is first created; see "Rotating the root password". |
| `MYSQL_PASSWORD` | from `DB_PASSWORD` | Compose fills it in. Do not set it. |

### What `SECRET_KEY` protects

| What | If the key changes or is lost |
|---|---|
| Authenticator (two-factor) secrets | People sign in with a recovery code, or an admin uses "Switch off two-factor" on their row in Site admin > People. |
| Sign-in provider client secret | Enter it again under Site admin > Sign-ins & sessions > Sign-in provider. |
| Outgoing mail password | Enter it again under Site admin > Email. |
| The blur on players' weather forecasts | Players see a differently blurred forecast. |

Changing the key does **not** sign anyone out, because a sign-in is a random
token kept in Redis.

### Signing everyone out

One person: Site admin > People, then "Force logout" on their row. There is no
button for everyone. With the bundled Redis, run:

```sh
docker compose exec -T chronicle-redis sh -c \
  "for p in 'session:*' 'user_sessions:*' 'trusted_device:*' 'user_trusted_devices:*'; do
     redis-cli --scan --pattern \"\$p\" | xargs -r redis-cli del
   done"
```

Everyone signs in again, with their two-factor code if they use one. Guests have
no password, so they need a new guest code. API keys keep working; revoke those
separately.

### Rotating the root password

The database reads `MYSQL_ROOT_PASSWORD` only when it is first created, so
changing `.env` does not change an existing one. Change it in both places:

```sh
docker compose exec -T chronicle-db mariadb -uroot -p'<old>' \
  -e "ALTER USER 'root'@'localhost' IDENTIFIED BY '<new>'; ALTER USER 'root'@'%' IDENTIFIED BY '<new>'; FLUSH PRIVILEGES;"
```

Then put the new value in `.env`. An older install may still use `rootsecret`.

### Client IP behind a reverse proxy

A proxy tells Chronicle the visitor's address in `X-Real-IP` or
`X-Forwarded-For`. Chronicle believes that **only** from an address in
`TRUSTED_PROXY_CIDRS`; for anyone else it records the address that connected.
Rate limits and the address in the sign-in log depend on it.

The default covers a proxy on the same machine or Docker network. It is wrong for
a proxy that arrives over a **mesh VPN** such as `100.64.0.0/10`: every visitor
is then recorded as the proxy and all share one rate limit.

**Site admin > Sign-ins & sessions > Visitor addresses** picks which header is
believed: `X-Real-IP`, `X-Forwarded-For` (read from the right, so an address the
visitor wrote is never used), neither, or Automatic: the first when sent, else the
second. The page shows how your own request was read and warns when something does
not fit.

To check from the log:

```bash
docker compose logs --tail 500 chronicle \
  | grep -oE '"?remote_ip"?[=:]"?[^ ",}]+' | sort | uniq -c | sort -rn | head
```

One private address on nearly every line means the header is not believed. Add
the proxy's own address, never its whole range: any machine in a trusted range
can pretend to be any visitor.

```
TRUSTED_PROXY_CIDRS=127.0.0.0/8,::1/128,10.0.0.0/8,172.16.0.0/12,192.168.0.0/16,fd00::/8,<proxy-address>
```

Then send false addresses from outside your network and read the log again:

```bash
curl -s -o /dev/null -H 'X-Forwarded-For: 203.0.113.99' \
  -H 'X-Real-IP: 203.0.113.98' https://your-instance/
```

If either false address appears, any visitor can choose the address you record.
Set the proxy to overwrite that header, or pick the header it does overwrite on
the Visitor addresses page. If your real address appears, the setup is right.

A value Chronicle cannot read stops the server at start and is named in the log.

## 6. Upgrade / redeploy

```sh
make backup                                 # 1. a backup of your own
docker compose pull                         # 2. fetch the new version
docker compose up -d --no-deps chronicle    # 3. swap Chronicle, leave database and Redis running
docker compose logs -f chronicle            # 4. watch it start
curl -s localhost:8080/api/version          # 5. what is running now?
```

Only step 5 proves the new version is running. Do not skip step 2: its output
shows whether anything new arrived.

Site admin > Home says when a newer release is out, on servers that run a release
build. The daily look at GitHub can be turned off under Site admin > Sign-ins &
sessions > Overview.

To run your own changed source instead of the published image, use the override
file. It names the result `chronicle:local`, so the two are never mixed up:

```sh
docker compose -f docker-compose.yml -f docker-compose.build.yml up -d --build
# or: make docker-all-local
```

When an update changes the database, the log shows in order `pending migration(s)
detected — backing up before applying`, `pre-migration backup complete` with the
backup's path, `migrations applied`, and `health check summary` with
`"failures":0`. With `BACKUP_REQUIRED=1` nothing is changed unless the backup
worked. An update that changes only a plugin's tables says so after the health
check and is backed up the same way.

If the container stops instead of reaching `"failures":0`, go to §7.

### One-way migrations: the calendar clean slate

An install that still holds the old calendar loses its calendar data on update.
Three plugin migrations delete it: `calendar/019_calv5_clean_slate`,
`timeline/002_calv5_clear_calendar_links` and
`sessions/006_calv5_clear_availability`. Undoing them brings nothing back; only a
backup does. Run `make backup` first and keep `BACKUP_REQUIRED=1`. To get the
data back later, restore the `chronicle_pre_migrate_manifest_<TS>.txt` made at
that start, and run the older version with it (§7, Scenario A).

### Deploying alongside the Foundry module and game system packages

Chronicle, the Foundry module and each game system are released separately. Update
them in this order:

1. **Back up.** Check that `BASE_URL` is the public `https://` address, because the Foundry connect line is built from it. If you change it, make a new connect line on the campaign's **Foundry** page (`/campaigns/:id/foundry`), under **Connection**. Keys already in use keep working.
2. **Update Chronicle** (steps 1 to 5 above).
3. **Update the Foundry module** inside Foundry. Chronicle shows the version each key last reported.
4. **Update the game systems:** Site admin > Game systems & modules > **Check now**, then update each one. An update adds only the sheet fields it brings. It never puts back a field a GM deleted and never changes pages.
5. **Match Foundry users** to their Chronicle members, then look at the status dot on the campaign's Foundry row.

### Which image is actually running?

Ask the program itself:

```sh
curl -s localhost:8080/api/version        # the commit, or the version name on a release build
```

Or in the browser: Site admin > Health & diagnostics > AI helper > "Which build
this server is running". Do not go by image labels or `docker inspect` on a tag:
they describe the last image fetched, which may not be the one running.

## 7. Rollback

Going back to an older version is safe in most cases: change the tag in
`docker-compose.yml` and start it (Scenario B). Restore a backup only when the
older version will not start or the data is wrong.

**Never run `make migrate-down` on live data without a backup and without
reading the migration's `.down.sql` file.** `000001_baseline.down.sql` deletes
every table. `000028_public_grant_subject.down.sql` deletes every page permission
given to the public.

**`docker compose down -v` deletes the backups too**, because they live in the
`chronicle-data` volume. Keep a copy elsewhere (§8).

### Downgrade behavior (ADR-045)

An older version starts on a newer database. It logs `database is AHEAD of this
build — skipping migrations and starting anyway`, and the Database page
(`/admin/database`) says "Database is newer than this app". What the newer
version added is out of reach until you update again.

If the older version needs a column the newer one removed, it refuses to start
with a "critical column" error. Then restore the backup (Scenario A).

- **A migration that failed halfway** stops the start, because running it again could do harm. Restore the backup made before the update, then start the version that belongs to it.
- **A failed start** waits `BOOT_FAIL_BACKOFF` before it exits and Docker tries again.

### Scenario A: health checks failed at boot (most common)

The container stops without serving anything. See why:

```sh
docker compose logs chronicle | grep -E 'health check|migration|critical column'
```

Then restore the backup Chronicle made just before the update. Find it with:

```sh
docker compose run --rm chronicle sh -c \
  'ls -lt /app/data/backups/chronicle_pre_migrate_manifest_*.txt | head -3'
```

1. Restore that file as in §9, "By hand", steps 2 and 3.
2. Put the previous version's tag in `docker-compose.yml` **before** you start Chronicle. The new version would apply the same update again.
3. `docker compose up -d chronicle`

Anything written after the backup is lost.

### Scenario B: server up, a feature is broken

Go back to the previous version. The database stays as it is.

```sh
# In docker-compose.yml: image: ghcr.io/keyxmakerx/chronicle:<previous-tag>
docker compose up -d --no-deps chronicle
```

A tag is a version without the `v` (`1.0.0`), or the first seven characters of a
commit. Write down what `/api/version` says before each update, and you have it.

### Scenario C: data corruption or accidental destructive admin action

Restore a backup made before it happened, from the admin page or by hand (§9). If
only one campaign is affected, its owner may be able to use a save point or the
trash instead, which leaves the other campaigns alone.

## 8. Backup procedure

Every server needs a backup each day, a copy on another machine, and a test that
it restores: run `./tools/restore-drill.sh` monthly and before updates
(`docs/RESTORE-DRILL.md`).

### Daily backup from the admin page

Site admin > Backups & restore > Daily backup makes one a day at the hour you
choose (server time) and keeps it for the days you choose. A failed one shows on
that page and is mailed to the site admins when email is set up. Use this or a
cron job, not both.

### From the command line

```sh
make backup                                   # database, files and sign-ins
make backup BACKUP_ARGS="--no-media"          # leave out uploaded files
make backup BACKUP_ARGS="--no-redis --retention 30"
make backup-check                             # test without writing anything
make backup-list                              # show what is there
```

Without `make`: `docker compose exec -T chronicle /app/scripts/backup.sh`. It ends
with `BACKUP=ok`, or `BACKUP=failed` and a reason. Each run writes up to five files
to `BACKUP_DIR`:

- `chronicle_db_<TS>.sql.gz`: the database.
- `chronicle_media_<TS>.tar.gz`: uploaded files and installed packages.
- `chronicle_extras_<TS>.tar.gz`: the signing secret Chronicle made, and installed extensions. Keep it as private as the database.
- `chronicle_redis_<TS>.rdb`: sign-ins. A failure here does not fail the backup.
- `chronicle_manifest_<TS>.txt`: a list with checksums. A restore starts from this file, so keep the set together.

The same run deletes its own files older than `BACKUP_RETENTION_DAYS`. Backups
made before an update (`chronicle_pre_migrate_*`) are deleted by Chronicle after
7 days. Copies made before a restore (`chronicle_pre_restore_*`) are never
deleted for you.

### Cron (daily at 03:00)

```cron
0 3 * * * cd /opt/chronicle && /usr/bin/make backup >> /var/log/chronicle-backup.log 2>&1
```

### Offsite copy

- `rsync`, with the volume path `docker volume inspect` shows:
  ```sh
  rsync -avz /var/lib/docker/volumes/chronicle_chronicle-data/_data/backups/ backups@host:/srv/chronicle/
  ```
- Or `rclone` to S3, B2 or similar in the same cron job.

Keep `.env` somewhere safe too, apart from the backups, which do not contain it.

## 9. Restore procedure

A restore replaces the whole database. Both ways first save the current one, so
you can go back.

### From the admin page

Site admin > Backups & restore > Restore lists every backup. Type `RESTORE` on
the row and confirm. Everyone else sees a "Back in a few minutes" page while
Chronicle saves the current database as a "Before a restore" backup, restores,
and brings the old data up to date with the running version. People missing from
the backup are signed out. Your own page follows along and shows the result.
After restoring a backup from another server, restart Chronicle once so it uses
the signing secret that came with it.

If it fails, the site stays closed, also after a restart. Your page then shows
what went wrong, whether the database was touched, the name of the saved copy,
the command to restore it by hand, and a "Leave maintenance anyway" button. As a
last resort delete `/app/data/backups/.chronicle-maintenance` and restart the
container. A restore by hand removes that file itself.

While the site is closed `/healthz` still answers 200, with
`{"status":"maintenance"}`. Everything else answers 503.

### By hand

```sh
make backup-list                 # 1. pick a chronicle_manifest_<TS>.txt
docker compose stop chronicle    # 2. the script refuses while Chronicle runs

# 3. Type RESTORE when asked. --force is needed whenever the database has tables.
docker compose run --rm chronicle sh /app/scripts/restore.sh \
  --manifest /app/data/backups/chronicle_manifest_<TS>.txt --force

docker compose start chronicle   # 4. an older backup is brought up to date here
docker compose logs -f chronicle
```

`make restore RESTORE_ARGS="--manifest … --force"` is the same as step 3. If your
Chronicle container has another name or port, add
`-e CHRONICLE_SERVICE_ADDR=<host:port>` after `run`, so the script can see
whether it is still running.

### Verifying a restore

Count the characters players have claimed and compare with what you expect:

```sh
docker compose exec -T chronicle-db sh -c \
  'MYSQL_PWD="$MYSQL_PASSWORD" mariadb -u "$MYSQL_USER" "$MYSQL_DATABASE" \
     -e "SELECT COUNT(*) AS claimed_characters FROM entities WHERE owner_user_id IS NOT NULL;"'
```

Then sign in as a player whose character is older than the backup, open
`/campaigns/:id/characters`, and check that it is listed under Yours.

### Common restore arguments

- `--db-only`: leave the uploaded files, signing secret and extensions alone.
- `--media-only`: leave the database alone.
- `--yes`: do not ask for `RESTORE`.
- `--force`: allow a database that has tables, or a media folder that has files.
- `--no-safety-backup`: do not save the current database first. Use it only when that database is too broken to save.
- `--from-inside`: for the admin page only. By hand it is refused.

### Unhappy paths

| `RESTORE=failed reason=` | Cause | Fix |
|---|---|---|
| `server_running` | Chronicle still answers at the address shown. | `docker compose stop chronicle`, then try again. |
| `target_not_empty` | The database or media folder has data. | Add `--force` if you mean to replace it. |
| `safety_backup_failed` | The current database could not be saved. Nothing was changed. | Fix the disk or the error shown, or add `--no-safety-backup`. |
| `sha_mismatch` | A file is damaged or belongs to another backup. | Use another backup. |
| `tarball_unsafe` | An archive would write outside its folder. Nothing was changed. | Do not use it. It is damaged or was tampered with. |
| `db_load_failed` | Loading stopped halfway. The database is not usable. | Fix the error shown and restore again, or restore the `chronicle_pre_restore_*` copy. |

### Redis restore

Nothing to do. Redis holds sign-ins and short-lived data only, and the restore
script leaves it alone. If it is ever empty, everyone signs in again. The bundled
Redis starts from its own append-only files and ignores a copied `dump.rdb`.

## 10. Troubleshooting common boot failures

The headings are the messages in the log.

### `database migration <N> is DIRTY` / `migration <N> is in DIRTY state`

A database update failed halfway. Restore the backup made before it (§7,
Scenario A). Or, if you know the database well, repair the tables and
`schema_migrations` by hand.

### `database at migration <N> but code requires <M>`

The database is older than the program because a migration did not run. The lines
above it in `docker compose logs chronicle` name the error; also look at
`docker compose logs chronicle-db`.

### `<K> critical column(s) missing`

A migration did not finish, a column was removed by hand, or an older version is
running on a database that no longer has the column. Read the log; if an update
caused it, go to §7.

### `pre-migration backup skipped: mysqldump not on PATH`

The image has no `mariadb-client`. Fetch a current one with `docker compose pull
chronicle`, or rebuild your own:
`docker compose -f docker-compose.yml -f docker-compose.build.yml build --no-cache chronicle`.

### `pre-migration backup failed (non-fatal in default mode)`

The backup before an update failed and the update went on, because
`BACKUP_REQUIRED` is off. Usually the disk is full or `BACKUP_DIR` cannot be
written: `docker compose exec chronicle df -h /app/data`. Fix it before the next
update. With `BACKUP_REQUIRED=1` the start stops here instead.

### `WARNING: Cannot create /app/data/media or /app/data/backups`

The folder mounted from the host belongs to another user. The container runs as
user 1000:

```sh
sudo chown -R 1000:1000 /path/to/host/chronicle-data
```

### `SECRET_KEY must be set`

`.env` has no `SECRET_KEY`. Make one with `openssl rand -base64 32` and put it on
the `SECRET_KEY=` line. `SECRET_KEY must be at least 32 characters`, `SECRET_KEY
is still the example value` and `DB_PASSWORD must be changed from the default
value` are fixed the same way, in `.env`. If the database already exists, read the
next entry before you change `DB_PASSWORD`.

### `depends_on` waits forever for `chronicle-db`

The database container is not healthy: read `docker compose logs chronicle-db`
and check the host's disk space.

If it is healthy but Chronicle logs `Access denied`, `DB_PASSWORD` was changed
after the database was created. The database keeps its first password. Put the old
value back, or change it inside the database as well.

### `health check summary passed=K warnings=N failures=M` with `failures>0`

The start failed. The `health check FAILED` lines just above name what is wrong.
In production the log is JSON, so the numbers appear as `"failures":1`.

## 11. Security checklist

Before others can reach the server:

- [ ] `ENV=production`.
- [ ] `SECRET_KEY` comes from `openssl rand -base64 32` and is not in version control.
- [ ] `DB_PASSWORD` and `MYSQL_ROOT_PASSWORD` are long and random, not `chronicle` or `rootsecret`.
- [ ] `BASE_URL` is the `https://` address players use.
- [ ] `DB_TLS_MODE` is `skip-verify` for the bundled database, or `required` for one on another host.
- [ ] The first account is yours, not a leftover test account.
- [ ] Site admin > Sign-ins & sessions > Who can sign up is set the way you want.
- [ ] The reverse proxy or Cosmos does TLS, and port 8080 cannot be reached from the internet.
- [ ] Visitor addresses are right (§5, "Client IP behind a reverse proxy").
- [ ] A daily backup runs, a copy goes to another machine, and the restore drill passed.
- [ ] The start log shows no `health check warning`.

## 12. Out of scope

- Going back to a chosen minute. A backup is a snapshot.
- Running several copies side by side. Chronicle is one server.
- Encrypted backups. Encrypt the offsite copy yourself, for example with `gpg`.

Open an issue if one of these stops you.
