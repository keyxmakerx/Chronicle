# Chronicle Architecture

Chronicle is one Go program. A small core handles start-up, settings, database
connections, middleware and route wiring. Everything else is a Plugin, a System
or a Widget (rules between them: root `CLAUDE.md`). The full list of plugins and
widgets, each with its own `.ai.md`, is in `.ai/README.md`.

## Tiers

| Tier | Where | Server part | Browser part | Can be turned off |
|------|-------|---------|----------|-------------|
| **Plugin** | `internal/plugins/<name>/` | Yes | Yes | Core ones never; the others per campaign (`addons`) |
| **System** | External package; loader in `internal/systems/` | Serves its data | Tooltips, rules pages, scripts | Per campaign |
| **Widget** | `internal/widgets/<name>/` + `static/js/widgets/<name>.js` | Small API, if any | Mainly | No |

Loading a page (entity): the `entities` plugin renders the frame with Templ, the
widgets (title, tags, editor, attributes) load and draw their own part, and the
installed system answers tooltips for `@mentions` of game content.

## Core packages

`cmd/server/main.go` is the entry point and `db/migrations/` the core schema.
Everything else in the core is under `internal/`:

| Package | What it is for |
|---|---|
| `app/` | The `App` struct, wiring of every plugin, all adapters between plugins |
| `config/`, `middleware/`, `apperror/` | Settings, global middleware, error types |
| `database/` | Connections, core and plugin migrations, start-up health checks, backup before an update (`.ai.md`) |
| `systems/`, `extensions/`, `websocket/` | Game system loader, installable content and WASM, live updates (each has an `.ai.md`) |
| `templates/` | Shared Templ: `layouts/`, `components/`, `pages/` |
| `wire/` | Tests over the real route table: snapshot, public-route gates, import rules |
| `aiplug/` | The contract a plugin implements to give the AI engine its own blocks and lookups (ADR-071) |
| `patch/`, `concurrency/`, `changesource/` | Partial updates, "someone else changed this" checks, which door a write came through |
| `sanitize/`, `editordoc/`, `pagelink/` | HTML cleaning, editor JSON to HTML, page links in imported text |
| `permissions/`, `relmeta/`, `semver/`, `timeutil/`, `colour/`, `tilegrid/` | Small leaf packages shared where an import would make a cycle |
| `hexsketch/`, `mapsketch/`, `madeitems/`, `sitelook/` | Text form of hex maps and sketched maps, made-item pictures, the site's own look |
| `email/`, `notifyprefs/` | Email bodies, who wants which message |
| `hostinfo/`, `observability/`, `updatehealth/`, `maintenance/` | Which build runs, recent errors, how changed features do, the closed-for-restore mode |

The small shared packages import no plugin. Keep it that way: they exist so that
packages which may not import each other can share one rule.

## Plugin structure

```
internal/plugins/<name>/
  .ai.md         # purpose, files, routes, rules, footguns
  embed.go       # optional: go:embed for migrations and static files (ADR-030)
  handler.go     # Echo handlers: bind, call service, render
  service.go     # business logic; never imports Echo types
  repository.go  # hand-written SQL
  model.go       # domain models, DTOs, request/response structs
  routes.go      # route registration
  *.templ        # markup, beside the Go files; some use templates/
  migrations/    # the plugin's own tables
  static/js/     # the plugin's own scripts
```

## Systems

A system is an external package, never a folder in this repository. A site admin
installs it once for the whole site under Site admin > Game systems & modules,
and each campaign turns one on. `internal/systems/` is one flat package that
loads it. A package holds a manifest, data files and browser scripts, no Go code;
stat blocks and tooltips come from the fields its manifest declares.

## Widgets

```
internal/widgets/<name>/
  .ai.md       # widget docs
  handler.go   # optional API endpoints
  *.templ      # optional markup

static/js/widgets/<name>.js   # the widget; mounts on a `data-widget` element
```

`static/js/boot.js` mounts widgets. Other shared scripts sit in `static/js/`.

## Dependency flow

```
cmd/server/main.go
  -> internal/app/app.go      (database, Redis, settings, global middleware)
    -> internal/app/routes.go (repository -> service -> handler per plugin, routes)
```

Handlers depend on service interfaces and services on repository interfaces. A
plugin that needs another one declares the small interface it needs, and
`internal/app/` supplies an adapter. `TestPluginImportGuard` in `internal/wire/`
lists the direct imports that are allowed.

## Other top-level directories

- `docs/`: guides for operators and for people who build on Chronicle
- `extensions/`: example extensions; `sdk/go/`: the Go SDK for extension authors
- `scripts/`: `backup.sh`, `restore.sh`
- `test/`: `js/`, `e2e/` and `live/` suites; `testdata/`: fixtures
- `tools/`: CI guards (`.ai/conventions.md`) and asset builders
- `chatgpt/`: reference pictures and prototypes from earlier design work; nothing loads them
- `.claude/`: agents, hooks and skills
