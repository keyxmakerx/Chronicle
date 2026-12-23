# Operator Diagnostics

Read-only pages for site admins that report what a running server really serves:
the loaded version of each game system, the folder it comes from, and a
fingerprint of every file. They answer "Site admin > Game systems & modules says
v0.13.0, so why does the old widget show?" without shell access.

There is a catalog of small named checks. Run one at a time, or use the
[AI helper](#the-in-app-ai-helper-batch) to pick several, run them together and
paste the result to an AI assistant.

Code: `internal/systems/operator_diag*.go` (the checks), `health.go`,
`operator_batch.go` and `operator_picker.go`; the page is
`internal/plugins/admin/diagnostics_workspace.templ` and
`diagnostics_picker.templ`.

## What it catches

An installed package shows up only when three things happen: the new version is
unpacked, the loader picks it up, and the browser fetches the new files. Site
admin > Game systems & modules knows only the first.

- `loaded_version` differs from the installed version: the loader never picked it up. Rescan or restart.
- `loaded_version` matches but a file's hash is old: a bad unpack, or a second version folder hides the new one.
- A file is `MISSING`: a bad unpack.

## Endpoints

All need a site admin session and only read.

### `GET /admin/extensions/health` (JSON)

Every loaded system. Use it for tooling or to compare two installs.

```json
{
  "systems": [
    {
      "id": "drawsteel",
      "name": "Draw Steel",
      "loaded_version": "0.13.0",
      "source": "package",
      "dir": "/app/data/media/packages/systems/drawsteel/0.13.0",
      "files": [
        {
          "path": "manifest.json",
          "exists": true,
          "size": 4821,
          "sha256": "9f1c2a7b3d4e5f60",
          "mtime": "2026-06-24T18:02:11Z"
        }
      ]
    }
  ]
}
```

| Field | Meaning |
|---|---|
| `loaded_version` | The version served, which may differ from the installed one. |
| `source` | `package` (installed) or `bundled` (found in the server's own systems folder at start; usually none). |
| `dir` | The folder it serves from. |
| `files[]` | The manifest, the declared widget scripts and the text renderers. |
| `files[].exists` | `false` when that folder lacks the file. |
| `files[].sha256` | The first 16 hex characters. |
| `files[].mtime` | RFC3339, UTC. |

### `GET /admin/diagnostics` (markdown)

```
GET /admin/diagnostics                          # the catalog
GET /admin/diagnostics?name=system.versions     # one check
GET /admin/diagnostics?name=system.files&arg=drawsteel
GET /admin/diagnostics?name=probes              # commands to run yourself
```

An unknown name returns 404 and points at the catalog.

## Diagnostics

`diagnosticCatalog()` is the list that counts. Checks marked "large" are full
dumps: in the AI helper they need an explicit yes.

### `host.*`: which build is serving

These checks avoid two misreadings:

1. **An image label is not the running program.** `docker inspect <tag>` describes whichever image holds the tag now. `host.build` reads the program itself.
2. **An empty `grep /app/static` does not mean missing code.** Each plugin's files are compiled into the program and served at `/static/plugins/<slug>/`, so they are never on disk. `host.embedded` lists them.

| `name` | Arg | What you get |
|---|---|---|
| `host.build` | none | Source revision (or "not stamped", which does not mean old), `CHRONICLE_VERSION`, the executable, Go version, start time, host name, process id. |
| `host.deploy-check` | `[<marker[,marker2]>]` | Run after an update: the build, files that change on nearly every build, installed against loaded packages. A marker is looked for on disk and in the compiled-in files, reported apart. |
| `host.runtime` | none | Uptime, goroutines, CPUs, memory, garbage collection. |
| `host.errors` | `[<count>]` | Recent errors, newest first: time, status, method, route, error. Kept in memory only (ADR-051). |
| `host.errors-summary` | none | The same errors grouped by route and status. Usually the better first read. |
| `host.assets` | `[<path-substring>]` | Per CSS or JS file on disk: size, hash, time, and the `?v=` served; flags a mismatch. Large. |
| `host.asset-contains` | `<path>:<marker[,marker2]>` | Whether a file on disk holds each marker. Paths outside the static folder are refused. |
| `host.embedded` | `[<plugin-slug>]` | Every compiled-in plugin file. |
| `host.embedded-contains` | `<slug>:<path>:<marker[,marker2]>` | The marker check for those. |
| `host.widgets` | `[<name-substring>]` | Widgets have no version, so this gives a fingerprint and time for each, and where it came from. |
| `host.plugins` | none | Per plugin: its static address, compiled-in files, and applied against available migrations. |

Some checks read app state through a provider (`systems.Set*Provider`, wired in
`RegisterRoutes`). "Provider not wired" means nobody was asked, not that the
answer is none. `internal/app/operator_diag_wiring_test.go` fails when a provider
has no caller.

### Other diagnostics

| `name` | Arg | What you get |
|---|---|---|
| `system.versions` | none | One line per loaded system: id, version, source, folder. The first check for "is the new version live?" |
| `system.files` | `<system-id>` | Size, hash and time of each file, or `MISSING`. Without an argument it lists the ids. |
| `system.health` | none | Every system and file. Large. |
| `system.file-contains` | `<system-id>:<path>:<marker[,marker2]>` | Whether a served file holds each marker. |
| `packages.installed-vs-loaded` | none | Each installed package against what the loader serves; flags `NOT loaded` and `MISMATCH`. |
| `packages.on-disk-versions` | none | Every version folder, tagged `[installed-db]` and `[LOADED]`. Shows an old folder hiding the new one. |
| `packages.prune-preview` | none | Version folders that could be deleted, with sizes. Deletes nothing. |
| `systems.load-events` | none | What the loader did since the start: `discovered`, `skipped` with the reason, `failed`. |
| `campaigns.list` | none | Id, name and slug of each campaign, for the checks below. |
| `campaign.config` | `<campaignId>` | Features that are on, and the blocks placed on dashboards and page templates. |
| `campaign.surfaces` | `<campaignId>` | Which calendar page each address opens, read from the live routes, and where the sidebar points. Routes nobody declared show as unclassified. |
| `calendar.stats` | `<campaignId>` | Calendar counts, the plugin's migrations and its Foundry sync state. |
| `entity.types` | `<campaignId>` | Page types: id, slug, preset category, page count. |
| `entity.find` | `<campaignId>:<nameQuery>` | Pages by name or slug. |
| `entity.fields` | `<campaignId>:<entityIdOrSlug>` | One page's stored fields, redacted and shortened. An empty `fields_data` is why a sheet shows blank. |
| `entity.sync-mappings` | `<campaignId>:<entityIdOrSlug>` | Its links to Foundry actors. None means nothing syncs to it. |
| `entity.field-coverage` | `<campaignId>:<entityTypeIdOrName>` | How many of a type's declared fields are filled in, emptiest first. |
| `sync.inbound` | `<campaignId>:<entityIdOrSlug>` | The last updates Foundry sent for one page. In memory; lost on restart. |
| `sync.recent` | none | The last updates for all pages: is anything arriving? |
| `probes` | none | The commands below. |

To trace a missing value, run `sync.inbound` (did Foundry send it?), then
`entity.fields` (was it stored?), then `entity.field-coverage` (does the type
declare it?). Sent but not stored is a storage bug. Never sent is a mapping gap.
Stored but blank on the sheet is a drawing problem.

## Probes

Commands for what the server cannot see: the browser, the disk, the logs, the
container. Chronicle never runs them. You run them and paste the output into the
`PASTE OUTPUT BELOW:` slot. Fill in `<chronicle>` and `<db>` (container names),
`<media>` (from `system.versions`) and `<campaignId>`.

Two are marked **TRAP**: people run these commands anyway, so the probe says how
they mislead and which check answers better.

| ID | Where | What it tells you |
|---|---|---|
| `image-digest` | docker | **TRAP.** The image the container runs against the image the tag points at. Prefer `host.build`. |
| `plugin-asset-grep` | docker | **TRAP.** Always empty for compiled-in plugin files. Prefer `host.embedded`. |
| `container-restart-time` | docker | Whether the container was recreated for this update. |
| `binary-in-container` | docker | The program's file time and the container's clock, from outside. |
| `served-widget-version` | browser console | The `?v=` on each widget address. |
| `page-asset-tokens` | browser console | Every versioned file the page loaded. |
| `served-widget-content` | browser console | Whether a fetched widget holds a marker. |
| `package-version-dirs` | docker | Every installed version folder. |
| `package-file-marker` | docker | Which version folder holds the new code. |
| `chronicle-logs` | docker | The loader's own lines: installs, replaced copies, ignored duplicates. |
| `plugin-schema-versions` | sql | Applied plugin migrations. |
| `packages-db-state` | sql | Installed and pinned versions and their paths. |
| `entity-type-tree` | sql | Page types and counts for a campaign. |
| `sync-mapping-orphans` | sql | Foundry links that point at deleted pages. |

## Security model

1. **Read-only.** A check reads in-process state and stats or hashes files that are already served. It writes and runs nothing.
2. **Site admins only.** The routes sit on `adminGroup`.
3. **Redacted.** Every output passes through `redactSecrets`. It hides the value after any key that contains `password`, `secret`, `token`, `api key`, `private key`, `authorization` and similar, plus bearer tokens, credentials in URLs and database addresses, and email addresses. Checks must be free of secrets anyway; this is a backstop.
4. **Probes are text.** Nothing leads from a request to docker, a shell or SQL.

## Adding a diagnostic or probe

A diagnostic is one struct in `diagnosticCatalog()`
(`internal/systems/operator_diag.go`): `Name`, `Title`, `Desc`, `ArgHint` (empty
when it takes no argument), `FullDump` when it is large, and `Run func(arg string)
string`, which returns markdown and must stay read-only. The catalog, the
redaction and the AI helper pick it up. Add it to a group in `operator_picker.go`.

A probe is one struct in `defaultProbes()`: `ID`, `Title`, `Where`
(`ProbeDocker`, `ProbeConsole`, `ProbeSQL` or `ProbeURL`), `Command` with
`<placeholder>` for what the operator fills in, and `Why`.

## Worked example: stale package install

Draw Steel v0.13.0 is installed but the sheet lacks a feature from it.

1. `system.versions`: a lower version means the loader never picked it up. Rescan or restart.
2. `system.files` with `drawsteel`: `MISSING` or an old hash means a bad unpack.
3. In the browser, `served-widget-version`: an old `?v=` is a cached address, so reload without the cache.
4. On the host, `package-version-dirs` and `package-file-marker`: an old folder hides the new one. Compare with the folder from step 1.

## The in-app AI helper (batch)

Site admin > Health & diagnostics > AI helper
(`/admin/diagnostics/workspace`) runs several checks at once after a person
approved them. The request comes from one of three places:

- **An everyday question**, such as "Did my deploy land?" (`diagnosticQuestions` in `operator_picker.go`). Each check it picks can be unticked.
- **Picked by hand** from the whole catalog in plain-word groups.
- **An outside AI.** "Copy checks for your AI" copies the list; "Paste an AI's request" takes the answer, also inside a ` ```json ` fence.

All three become the same request object and meet the same rules:

1. **Review and approve.** One row per check, with unknown names and large ones flagged. Nothing runs before **Approve & run**. A person reads the list first; that is the guard against a prompt injected into the AI.
2. **Copy the result:** one redacted document with what ran, what was skipped and each result.

```json
{
  "v": 1,
  "note": "why does Draw Steel serve the old sheet?",
  "full_dump": false,
  "calls": [
    { "name": "system.versions" },
    { "name": "system.files", "arg": "drawsteel" }
  ]
}
```

| Field | Meaning |
|---|---|
| `v` | `1`; may be left out. Another number is rejected. |
| `note` | Optional; repeated in the result. |
| `full_dump` | Must be `true` for a large check to run. |
| `calls[]` | `name` and an optional `arg`. |

- At most 50 calls and 64 KB per request; the result stops at about 256 KB and says so.
- Only names in the live catalog run. Unknown top-level keys are rejected.
- Approving parses the original text again and works out from the live catalog what may run, so a changed browser form cannot slip a check in.
- The same check with the same argument runs once.
- `note`, `name` and `arg` are cleaned before they are shown.
- Each run is logged as `admin.diagnostics_batch_run` in the admin activity, with who, from where and counts, never the content.
- These routes have no rate limit of their own.

The page also makes a short or long debug report
(`/admin/diagnostics/workspace/report`): the versions this server runs, read from
the program and the database.
