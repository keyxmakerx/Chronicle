# Contributing to Chronicle

Thanks for helping. Chronicle is a self-hosted worldbuilding app for tabletop
RPGs: Go, Echo v5, Templ, HTMX, MariaDB and Redis. It runs in production for
real people, so changes are small, verified and reviewed.

## Reporting a security problem

Do not post details in a public issue. Use the **Report a vulnerability**
button on the repository's Security tab if it is there; otherwise open an issue
that only says you have a security report, and the maintainer will arrange a
private way to share it. The repository has no security policy file and no
published contact address.

## Prerequisites

- Go 1.27 or newer (see `go.mod`)
- MariaDB 10.11+ (installed, or `make test-db-up` without Docker) and Redis 7+
- The `templ` CLI (`go install github.com/a-h/templ/cmd/templ@v0.3.1118`, the
  version CI uses)
- Nothing extra for `make tailwind`: it downloads the pinned standalone CLI
  into `bin/` on first use
- Node.js 20 for the JS tests (`make test-js`). The browser tests
  (`make test-e2e`, and the browser-driven cases in `make test-js`) also need a
  global Playwright install with Chromium; CI installs version 1.56.1.
- `golangci-lint` for `make lint`

## Local setup

```bash
git clone https://github.com/keyxmakerx/chronicle.git && cd chronicle
make generate            # templ + tailwind; generated files are not committed
make test-db-up          # MariaDB on port 13306 without Docker (user root, no password)
mysql -h 127.0.0.1 -P 13306 -u root -e 'CREATE DATABASE chronicle'
redis-server --daemonize yes
export DB_HOST=127.0.0.1:13306 DB_USER=root DB_PASSWORD= DB_NAME=chronicle
export SECRET_KEY="$(openssl rand -base64 32)"
make run                 # http://localhost:8080; migrations run on startup
```

`.env.example` lists every setting. `make run` and `make dev` (hot reload,
needs air) also read a `.env` copied from it; exported variables win. With
Docker, `make docker-up` starts MariaDB and Redis on localhost in place of the
`test-db-up` and `redis-server` lines (set `MYSQL_ROOT_PASSWORD` in `.env`
first). To use your own MariaDB, point `DB_*` at it and create the database first.
`make test-db-down` stops the local one. A new `SECRET_KEY` makes stored
two-factor, sign-in provider and SMTP secrets unreadable, so keep one value while
you work. The first user to register becomes the site
admin.

To run the whole stack from your working tree, use `make docker-all-local`.
`make full-stack-check` builds it, waits for `/healthz`, and tears it down
again; CI runs the same command.

## Running tests

- `make verify` runs what the CI "Build & Test" and "JS tests" jobs run: templ,
  build, vet, the repository guards, `go test ./... -short`, and the JS tests.
  Run it before you push. CI splits the JS tests into groups on separate
  runners (`tools/js-test-files.sh`); locally they run as one suite. A failed
  run in CI ends by naming its failed tests again
  (`tools/js-test-failures.sh`), so look at the end of the job's log first.
- `make test-e2e` runs the Playwright specs in `test/e2e/` against Chromium.
- `make test-live` runs the live checks in `test/live/`: it starts the real
  binary on an emptied scratch database (`tools/live-checks.sh`; defaults suit
  `make test-db-up` and a local `redis-server`) and drives it in a browser, as
  the operator's click-path checks do. Each check names the issue it stands in
  for. The CI "Live checks" job runs them only by hand (Actions > Live
  checks > Run workflow) before a large update; pull requests do not wait for
  it. The pictures they take are not compared.
- A change to a feature people use adds an entry to `updatehealth.Changed`
  (`internal/updatehealth/changed.go`): a new ID, the name a site admin knows
  it by, the routes that serve it and a page to try it. After the update, the
  server counts its uses and failures and Site admin Home's Needs you lists it
  only if it fails, or if it is still short of 10 uses after 14 days. Remove
  entries that have passed. `internal/wire` fails on a route that matches
  nothing.
- `make test-int-local` runs the database-backed tests against the local test
  MariaDB. Those tests skip when no database answers, so a plain `go test`
  can pass without running them. The CI "Database tests" job runs them over
  the whole module, so a new package's database tests run with no list to edit.
- `make lint` runs golangci-lint; it is its own CI job and not part of `verify`.
- `make test-freshdb` replays every migration against an empty schema.
- Tests are table-driven, with interfaces at every service and repository
  boundary.

## Code layout

| Tier | Location | What it is |
|---|---|---|
| Plugin | `internal/plugins/<name>/` | A feature (auth, campaigns, entities, maps, calendar...) with handler, service, repository and templates |
| System | external repos | A game-system content pack, installed from Site admin > Game systems & modules |
| Widget | `internal/widgets/<name>/` | A reusable UI block that mounts through `data-widget` and fetches its own data |

Shared code lives in `internal/middleware`, `internal/apperror`,
`internal/config`, `internal/database` and `internal/templates`. Core
migrations are in `db/migrations/`; each plugin's are in its own `migrations/`
directory. Read a plugin's or widget's `.ai.md` before changing it, and see
`.ai/README.md` for the index and `.ai/architecture.md` for the design.

## Conventions

The full list is in `CLAUDE.md` and `.ai/conventions.md`. The ones reviewers
check most:

- **Layering.** Handlers bind, call a service and render. Services own the
  business rules and never import Echo. Repositories own hand-written SQL.
  Plugins reach each other through service interfaces, never another plugin's
  repository. Errors are the domain types in `internal/apperror/`.
- **Migrations are append-only.** Never edit, delete or renumber a migration
  that has landed. New DDL is idempotent (`IF NOT EXISTS` / `IF EXISTS`). A
  migration changes schema only; a one-time data fix is an idempotent
  reconciler in code. Core migrations reference only core tables.
  `make verify` runs the immutability and numbering guards.
- **Comments say why, briefly.** Every package and exported type gets a doc
  comment. No history, task IDs, dates or `file:line` pointers in comments;
  put those in the PR description. Deferred work is `TODO(#issue)`.
- **UI follows `.ai/ui-standard.md`.** Any visible change starts from it.
- **Naming.** `snake_case.go` and `snake_case.templ` files, `PascalCase`
  exported types, `camelCase` JSON.
- **Do not run `gofmt -w` over globs.** The tree is not plain-gofmt clean, so
  that rewrites unrelated files. Edit in place.

## How work is tracked

Work lives in GitHub Issues. Start from an existing issue, or open one for
what you plan to change, before you write code. Bugs, features and follow-ups
you find along the way each get their own issue. Do not add backlog, status or
handoff markdown files.

## Pull requests

- Keep the change small and inside the issue's scope.
- Fill in `.github/pull_request_template.md`: a `Fixes #N` line, a security
  line, what changed and why, and a test plan.
- Say which commands you ran and their results. For changes that touch
  migrations, repositories or startup wiring, boot the app against a real
  database and say so (see "When a PR needs boot verification" in
  `.ai/conventions.md`).
- Update the docs that describe behavior you changed (the plugin's `.ai.md`,
  `.ai/`, or `docs/`) in the same PR.
- CI must be green.

Chronicle is licensed under the [GNU AGPL v3](LICENSE).
