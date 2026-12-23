# Troubleshooting

Problems whose cause is not where they show.

## Templ Files Not Updating

**Symptom:** a `.templ` change does not show in the browser.

**Cause:** the generated `_templ.go` files are old. They are not in git.

**Fix:** `make templ`, or run `make dev`, which watches `.templ` files.

---

## HTMX Requests Returning Full Page

**Symptom:** clicking something puts a whole page inside the page.

**Cause:** the handler does not check `middleware.IsHTMX(c)` before rendering.

**Fix:** check it and render the fragment. Pattern in `.ai/conventions.md`.

---

## MariaDB "parseTime" Error

**Symptom:** `Scan error on column 'created_at' … driver.Value type []uint8 … to a time.Time`

**Cause:** `DATABASE_URL` is used as it is and lacks `parseTime=true`. Chronicle
adds that only when it builds the address from `DB_HOST` and the others.

**Fix:** `user:pass@tcp(localhost:3306)/chronicle?parseTime=true`

---

## Migration "dirty database" Error

**Symptom:** `make migrate-up` or the server's start says version N is dirty.

**Cause:** a migration stopped halfway.

**On a live server:** restore the backup made before the update
(`docs/deployment.md` §7, Scenario A).

**On a development database:**
1. Repair the tables by hand to what migration N intended. Never edit a migration that has been applied; a correction is a new idempotent one.
2. `migrate -path db/migrations -database "$DATABASE_URL" force N`
3. `make migrate-up`

---

## Redis Connection Refused in Dev

**Symptom:** the server stops with "failed to connect to Redis".

**Fix:** `make docker-up` starts MariaDB and Redis.

---

## Integration tests all skip

**Symptom:** `make test` is green, but nothing that needs a database ran.

**Cause:** those tests skip, not fail, when no database answers. A green run
without a database proves nothing about them. `make test-int` fails when none ran.

**Fix:** `make test-int-local` starts a throwaway MariaDB on port 13306 and runs
them. It needs the `mariadbd` program on the machine; install MariaDB if it says
so. With Docker, run `make docker-up` and then `make test-int` with
`CHRONICLE_TEST_DB_DSN='root:<MYSQL_ROOT_PASSWORD>@tcp(127.0.0.1:3306)/'`. It has
to be root: each test creates its own database.

Starting `mariadbd` by hand has two traps the script avoids: as root it needs
`--user=root`, and a socket path over about 107 characters fails with an error
that does not mention length.

---

## A plugin's CSS or JS "isn't in the container"

**Symptom:** `grep` or `ls` under `/app/static` finds no trace of a plugin's file.

**Cause:** most plugins' files are compiled into the program (`embed.go`) and
served at `/static/plugins/<slug>/`. No shell command sees them.

**Fix:** an empty grep is expected. Look at the plugin's `embed.go`, or run the
`host.embedded` check (`docs/operator-diagnostics.md`).
