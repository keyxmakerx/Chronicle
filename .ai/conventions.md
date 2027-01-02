# Coding Conventions

How code is written here, and the rules CI and reviewers check. Adding a
plugin: `docs/build/built-in-plugin.md`. UI rules: `.ai/ui-standard.md`.

## Handler Pattern

Bind, call the service, render. No business logic, SQL, repository calls or side effects.

```go
func (h *Handler) Create(c *echo.Context) error {
    var req CreateRequest
    if err := c.Bind(&req); err != nil {
        return apperror.NewBadRequest("invalid request body")
    }
    campaign, err := h.service.Create(c.Request().Context(), auth.GetUserID(c), req.ToInput())
    if err != nil {
        return err
    }
    if middleware.IsHTMX(c) {
        return middleware.Render(c, http.StatusCreated, CampaignCard(campaign))
    }
    return middleware.Render(c, http.StatusCreated, CampaignShow(campaign))
}
```

- Use `middleware.IsHTMX(c)`, never a local copy. It is false for a boosted navigation and for Back/Forward restores, which both need the whole page.
- Echo is v5: handlers take `*echo.Context`, and `c.Response()` is a plain `http.ResponseWriter`. Read the status, size or committed flag through `middleware.ResponseState(c)`.
- Serve a file from disk with `middleware.ServeFile` or `ServeAttachment`. `c.File` only opens paths under the working directory.
- Read an error's status with `echo.StatusCode(err)`. Echo's own 404, 405 and 413 are not `*echo.HTTPError`.

## Service Pattern

Services own the business logic. They take and return domain types and never import `echo` or HTTP types.

## Repository Pattern

Repositories own the SQL, one per aggregate root, hand-written with `database/sql` and `?` placeholders. Turn `sql.ErrNoRows` into `apperror.NewNotFound`. A repository that joins a caller's transaction runs on `database.Q(ctx, db)`.

## Templ Component Pattern

Components take their data as function arguments. Layouts live in `internal/templates/layouts/`. Generated `*_templ.go` files are not committed; run `make templ` after an edit.

## Error Handling

Return domain errors from `internal/apperror`; never a raw database error.

| Constructor | Status |
|---|---|
| `NewBadRequest(msg)` | 400 |
| `NewUnauthorized(msg)` | 401 |
| `NewForbidden(msg)` | 403 |
| `NewNotFound(msg)` | 404 |
| `NewConflict(msg)` | 409 |
| `NewValidation(msg)` | 422 |
| `NewTooManyRequests(msg)` | 429 |
| `NewInternal(err)` | 500; logs `err`, shows a general message |
| `NewInternalMessage(msg, err)` | 500; logs `err`, shows `msg` |

`SafeMessage(err)` and `UserMessage(err, fallback)` give the text a person may see.

## Partial-Update Endpoints (nil-preserve semantics)

An absent key keeps the stored value, an explicit `null` clears it, a present value replaces it. This holds on every update endpoint.

A plain pointer cannot tell "absent" from "null", so use `patch.Field[T]` (`internal/patch`):

```go
stored.Summary = input.Summary.Ptr(stored.Summary) // nullable column: null clears
stored.Status  = input.Status.Val(stored.Status)   // NOT NULL column: null keeps the value
```

- Validate the merged value. An absent name is not an empty name.
- A field the caller may not write becomes absent, never null: refusing a write must not erase the value.
- For many optional fields, load, merge and write.
- `internal/patch/partial_update_contract_test.go` lists every `Update*Input`. A new one goes in `contractGoverned` (partial) or `fullReplaceByDesign` (a form that posts every field, with the reason). `notYetSwept` stays empty.
- Test all three cases. Document the endpoint where it is described: `API-CONTRACT.md` in the Foundry module repository, or the plugin's `.ai.md`.

## Create Endpoints: visibility comes from the campaign

When a create leaves out `is_private`, the campaign's `DefaultVisibility` decides. A handler resolves it with `CampaignContext.NewPagePrivacy`, which applies `CampaignSettings.ResolveNewEntityPrivacy`. The request field is `patch.Field[bool]`, because a plain `bool` would read "left out" as public.

- An explicit `false` stays public. A path with no client input, such as the bestiary import, calls `DefaultsToPrivate()`.
- A Player's or Scribe's new page is always open to players. They could not see their own page if it were hidden.
- If the campaign cannot be read, the page is created private and the failure is logged.
- Read the setting at most once per request; one sync batch can carry 2000 changes.

## Tests

Table-driven, with interfaces at every service and repository boundary. A test that needs a database calls `dbtest.Open` (`internal/database/dbtest`), which makes a migrated throwaway schema from `CHRONICLE_TEST_DB_DSN` and drops it afterwards. `make test-int-local` sets that variable.

## Widget Registration (Frontend JS)

A widget mounts on `data-widget="<slug>"`, fetches its own data and renders itself:

```js
Chronicle.register('editor', { init(el, config) {}, destroy(el) {} })
```

An optional `update(el, fresh)` keeps the mounted widget through a page refresh. It is called in place of destroy and init. `fresh` is the new element and its `data-*` values may differ, so `update` must bring the widget fully up to date. Example: `static/js/widgets/entity_notes.js`.

Register the script as in "Plugin registration" below. A mount no one registers renders as an empty box.

## File Naming

| Context | Convention | Example |
|---------|-----------|---------|
| Go, Templ, JS | `snake_case` | `event_nights.go`, `customize_look.templ`, `entity_notes.js` |
| Tests | beside the file | `service_test.go`, `test/js/<name>.test.mjs` |
| Migrations | `NNNNNN_description.up.sql` (core), `NNN_description.up.sql` (plugin), each with a `.down.sql` | `000001_create_users.up.sql` |
| Docs for a plugin or widget | `.ai.md` in its folder | `internal/plugins/auth/.ai.md` |

## Comment Conventions

- Every package has a doc comment, and every exported type has one starting with its name.
- Other comments say why the code is the way it is. Leave out what the code already says.
- A comment may point at one stable thing: an ADR (`ADR-058`), a test name or an issue (`#613`, `owner/repo#12`).
- Never write: how a bug was found, "before this fix", "this PR", task IDs (`C-…`), `cordinator/` paths, dates, or `file:line`. Those go in the PR description.
- A comment about code that is gone is a bug.
- Deferred work names an open issue: `// TODO(#613): stop echoing untouched fields back on update`.

`tools/check-comment-clutter.sh` fails a branch whose new comments break this. A line that needs an exception ends with `clutter-ok`.

## Schema, Migrations and Permissions

### Two-Tier Schema System (ADR-028)

- **Core** (`db/migrations/`): run first, by golang-migrate. A failure stops the boot.
- **Plugin** (`internal/plugins/<name>/migrations/`, embedded through `embed.go`): run by `RunPluginMigrations` after core. A failure switches off that plugin and the site keeps serving.

Boot order, backups, health checks and resume rules: `internal/database/.ai.md`.

### Migration Safety Rules

Code cites these by number, so keep the numbering.

1. **ENUM values**: add a value with `ALTER TABLE` in the same or an earlier migration than its first use.
2. **Seed data**: a row for the slug may already exist. Use `UPDATE` or `INSERT ... ON DUPLICATE KEY UPDATE`.
3. **Down migrations**: if the up updates a row, the down reverts it. Delete only rows the same migration inserted.
4. **ENUM in down migrations**: move rows off the added value before removing it.
5. `internal/database/migrate_test.go` checks ENUM values used in migrations. Add new ones to its lists.
6. **Plugin tables** live in the plugin's own `migrations/`. A new plugin with migrations needs an `embed.go` and a file in `cmd/server` whose `init` calls `addPluginSchema(rank, slug, fs)`. A plugin whose tables point at another plugin's needs a higher rank.
7. **Layering**: core migrations name only core tables. Core runs first, so one that names a plugin table (`api_keys`, `maps`, `calendars`) crashes a new install. Split a change that needs both.
8. **Idempotent DDL**: `ADD COLUMN` and `CREATE TABLE` use `IF NOT EXISTS`; `DROP` uses `IF EXISTS`. A half-applied migration runs again. `TestMigrations_IdempotentDDL` checks new files.
9. **Append-only**: never edit, delete or renumber a migration a live database may have applied. Removing one stops the boot, because golang-migrate needs every file up to the recorded version (ADR-044, ADR-045). `tools/check-migration-immutability.sh` checks it.
10. **Schema only**: a one-time data fix is a reconciler, never a migration: a service method run at boot, when an add-on is switched on, or by the owner (example: `internal/app/setup_pc.go`). It is safe to run twice, uses one transaction per group of rows, and matches only the old shape. If it rewrites rows, tell the operator to back up first, because the boot backup runs only when a migration is pending.
11. **Boot contract** (ADR-045): a backup is taken only when a migration is pending; a database ahead of the build warns and boots; a dirty database stops the boot. `ExpectedCoreMigrationVersion` (`internal/database/migrate_state.go`) must equal the highest core migration.
12. **Unique numbers**: one file per number per folder, checked by `tools/check-migration-numbers.sh`. When two open PRs collide, the second to merge renumbers its own files and `ExpectedCoreMigrationVersion`.

### Permission Model

Roles: site admin > Owner > Scribe > Player > public visitor (`RoleNone`). `internal/permissions` holds the role constants and `CanSeeDmOnly` for packages that cannot import `campaigns`.

**DM team** below means the Owner plus the co-DMs the Owner granted (`CampaignSettings.DmGrantIDs`). Only they see and write GM-only (`dm_only`) content: `permissions.CanSeeDmOnly(role, granted)` to read, `CampaignContext.CanAuthorDmOnly()` to write.

| Resource | View | Create | Edit | Delete | Hide from players |
|----------|------|--------|------|--------|----------------|
| Campaign | Player | any account | Owner | Owner | -- |
| Categories (entity types) | Player | Owner | Owner | Owner | -- |
| Pages (entities) | Player* | Scribe | Scribe with write access to the page | Owner | DM team |
| Page permissions | DM team | DM team | DM team | DM team | -- |
| Tags | Player* | Scribe | Scribe | Scribe | DM team |
| Relations | Player* | Scribe | Scribe | Scribe | DM team |
| Calendar | Player* | Owner | Owner | Owner | -- |
| Event kinds, eras, a hidden moon | DM team | DM team | DM team | DM team | -- |
| Calendar events | Player* | Scribe | Scribe | Owner | DM team |
| Timeline | Player* | Owner | Owner | Owner | Owner |
| Timeline events | Player* | Scribe | Scribe | Scribe | Owner |
| Maps | Player* | Owner | Owner | Owner | -- |
| Markers | Player* | Scribe | Scribe | Owner, or the Scribe who made it | DM team |
| Drawings | Player* | Scribe | DM team, or the Scribe who made it | DM team, or the Scribe who made it | DM team |
| Tokens | Player* | Scribe | Scribe | Owner | Scribe |
| Map layers | Player | Owner | Owner | Owner | -- |
| Fog of war | Owner | Owner | -- | Owner | -- |
| Game nights | Player | Scribe | Scribe or DM team | DM team | -- |
| Notes | Player+ | Player+ | Player+ | Player+ | -- |
| Tag-permission groups | Owner | Owner | Owner | Owner | -- |
| Player groups | DM team | DM team | DM team | DM team | -- |
| Saved designs | Owner | Owner | Owner | Owner | -- |

- Most "Player" views also open to visitors when the campaign is public. A visitor sees only what is shown to everyone.
- The Scribe who hides a token can no longer see it.
- \* Less what is GM-only or limited by custom permissions.
- \+ Your own notes, plus notes shared with the party, with you by name, or (for the DM team) with the GM. A private note is private from the GM too.
- A player also edits the text, picture and permitted fields of a page they own.

## Formatting: no `gofmt -w` over globs

The tree is not `gofmt` clean, so `gofmt -w` over a package or glob reformats unrelated files. Format only files you wrote.

## CI tenet-enforcement guards

`make verify` runs the local CI sequence, guards included. The Makefile's `verify` target and `.github/workflows/ci.yml` are the full lists, and each script's header says what it checks. "New lines" guards look only at lines the branch adds.

| Guard | Checks | Fails when |
|---|---|---|
| `tools/check-plugin-isolation.sh` | new lines | a guarded plugin's slug appears as text outside that plugin (T-B2). The list is at the top of the script; `calendar`, `armory`, `timeline`, `syncapi` and `foundry_vtt` are on it, and `maps`, `media`, `sessions` and `settings` are not |
| `TestPluginImportGuard` (`internal/wire`) | whole tree | a plugin imports another that is not in its baseline. `auth`, `campaigns`, `addons`, `audit`, `settings`, `smtp` and `media` are open to all |
| `internal/wire/wire_contract_test.go` | whole tree | a route, its auth class, handler or middleware chain differs from `routes_snapshot.txt` |
| `internal/wire/foundry_public_ratelimit_test.go` | whole tree | the public Foundry manifest routes lose their rate limit |
| `internal/sanitize/invariant_test.go` | whole tree | a function in a `service.go` takes HTML input and does not reach `sanitize.HTML` |
| `tools/check-v2-motion-discipline.sh` | new lines, plus all of `internal/templates/layouts/` | `transition: all`, or a fixed `duration-75`/`duration-100` in the layouts. Exempt one line with `/* OK exempt: … */` |
| `tools/check-css-emissions.sh` | built stylesheet | a selector in `tools/css-emissions.txt` is missing |
| `tools/check-page-scripts.sh` | whole tree | a page templ adds a `<script src>`. It is stripped on boosted navigation |
| `tools/check-widget-mounts.sh` | whole tree | a `data-widget` has no registered script |
| `tools/check-customize-discipline.sh` | listed files | Customize pages build controls or JSON by hand, or reload the page on a timer |
| `tools/check-templ-packages.sh` | whole tree | a folder of `.templ` files has no hand-written `.go` file. Dependency updates then cannot resolve it |
| `tools/check-decision-citations.sh` | warns only | a Cordinator decision is cited nowhere |

The page-script, widget-mount and accent-text allowlists, `z-index-ceiling.txt` and the live-check todo budget only shrink.

### Pre-merge rules that no guard checks

- A PR that adds an `hx-get` fragment lists every place that loads it. A PR that removes an endpoint shows each caller has moved.
- A PR that changes how a URL is served checks files already on disk too: extracted zips, cached files and generated manifests.
- A click handler inside an HTMX fragment is an inline `onclick`, never a `templ script` helper or a delegated `document` listener. A `templ script` tag does not reliably run before a swapped-in button is clicked. See `internal/plugins/foundry_vtt/onclick_handlers.go`.
- Keep `foundry_vtt/errors.go`, the table in its `.ai.md` and `error-catalog.json` in step (`errors_test.go`).

### Extending the guards

**Route snapshot.** After an intended route or middleware change, run `templ generate`, then `UPDATE_ROUTES_SNAPSHOT=1 go test ./internal/wire/...`. Commit `routes_snapshot.txt` and explain the change.

- The auth class comes from middleware names (`authClassRules`). A new auth middleware needs a rule there.
- It does not see middleware arguments. `RequireRole(RoleOwner)` changed to `RequireRole(RoleScribe)` leaves the line unchanged.
- It does not see global middleware or the `/static` mount.

**Sanitize snapshot.** After adding or removing an HTML input, run `UPDATE_SANITIZE_SNAPSHOT=1 go test ./internal/sanitize/...` and commit the snapshot.

## Cross-plugin import discipline

- A plugin reaches another only through an exported service interface or a middleware constructor. Never import its repository, store or test helpers.
- Declare the small interface you need in your own plugin. `internal/app` holds the adapter that connects it.
- `internal/app` is the only package that wires every plugin.
- A new import between plugins needs an entry in `pluginImportBaseline` in `TestPluginImportGuard`'s file, with the reason in the PR.

## Security

Security comes first (T-B1). A PR that touches an auth surface, a sanitizer call, a signed URL or a table name built into SQL says what it means for security.

### "The route is authorized" is not "the object is authorized"

Campaign middleware proves the caller belongs to the campaign in the URL. It proves nothing about an object loaded by its own id. For each such object:

1. Load it, and answer 404 if its campaign is not the route's.
2. Run the plugin's visibility check.
3. Only then look at a cache. A cache hit must never skip the check.

### Visibility filters take a `permissions.Viewer`, never a bare `(role, userID)` (ADR-049)

**An empty user id means anonymous.** It never means trusted, and is never a lookup key.

- Skip per-user rules only when `v.SkipsPerUserRules()` says so. Never test the user id yourself.
- Build a viewer with `permissions.RequestViewer(role, userID)`. It cannot make a trusted one.
- Code that is trusted, such as an export of the campaign's own rows, uses `permissions.SystemViewer(role)`, with a comment saying why.
- Check every path to a rule: pages, lists, child lists, graphs and dashboard blocks, not only callers of the function.
- Never invent an identity for an anonymous request, such as an `"anonymous"` user or a key per IP address. A shared identity is something anyone can write to.

### Auth surfaces

| Surface | Middleware | Who uses it |
|---|---|---|
| Web pages and their JSON | `auth.RequireAuth`, `campaigns.RequireCampaignAccess`, then `RequireRole` or `RequireCapability` | signed-in browser |
| Public-capable pages | `campaigns.AllowPublicCampaignAccess`, `RequireViewAccess` | anyone, on a public campaign |
| Site admin | `auth.RequireAuth`, `auth.RequireSiteAdmin`, and `auth.RequireReauth` on dangerous actions | site admin |
| Sync API, `v1` group (`syncapi/routes.go`) | `RequireAuthOrAPIKey`, `RequireKeyOwnerStillOwner`, `RequireSyncAPIAddon`, rate limit, `RequireJSONContentType` (415 on a write that is not JSON) | Foundry module, in-app widgets |
| Sync API upload, `v1Multipart` | the same without the JSON check, plus `RequireSessionCSRF` | `POST /api/v1/campaigns/:id/media` only |
| Foundry module manifest and zip (`foundry_vtt.RegisterPublicRoutes`) | rate limit; the signed campaign token is the only check | Foundry's update check |
| Notes app `/api/notes-app/...` | rate limit, `notes.RequireAppGrant`, `RequireCampaignAccess`; building routes add `notes.RequireBuildGrant` | a player's connected app |
| AI connector (`/api/ai/.../mcp`, `/api/ai/drop/:token`) | the handler checks the connection key, or the token in the link | the owner's AI app |
| Emailed links (`/rsvp/:token`, `/proposals/respond/:token`) | the token in the link | an invited player |
| `/ws` | the handler checks a session or an API key | browser, Foundry module |

The route snapshot shows the last five rows as class `none`, which means "no auth middleware", not "open".

### CSRF

`internal/middleware/csrf.go` checks a double-submit cookie on every write outside `/api/`. HTMX sends the token in `X-CSRF-Token`; a plain form sends `csrf_token`. Everything under `/api/`, `/ws` and `POST /csp-report` skip it, so a cookie-authenticated write under `/api/` needs its own protection: the JSON content-type check, or `RequireSessionCSRF`.

### Content Security Policy

- The enforced policy allows `'unsafe-inline'` and `'unsafe-eval'`, which Alpine.js needs. `sanitize.HTML` on every HTML field is what makes up for it.
- A stricter report-only policy (`script-src 'self'`) rides on every page. Browsers report what it would block to `POST /csp-report`, which logs each violation once.
- New code adds no inline script or handler, except the `onclick` rule for HTMX fragments above.

### Signed URLs

Both kinds are HMAC-SHA256 and compared with `hmac.Equal`, never `==`.

- **Media** (`/media/...`, `internal/plugins/media/signed_url.go`): covers the file, the viewer and an expiry (ADR-058). A link made for one signed-in person does not work for another. A link made for the sync API works without a cookie, because Foundry's `<img>` tags send none.
- **Foundry manifest** (`internal/plugins/foundry_vtt/token.go`): covers the campaign and its token version. It has **no expiry**, because Foundry keeps the install URL for good. Revoke it by rotating the version. The `foundry-vtt` prefix stops a media signature passing as one.

A picture is readable when at least one page that uses it is visible to the viewer. A picture no page uses falls back to campaign membership. An anonymous request for a private file gets 404, the same as an unknown id.

### Sanitization invariant

Every service method that stores HTML calls `sanitize.HTML` first. `internal/sanitize/invariant_test.go` follows calls inside the package and records each method in `sanitize_invariant_snapshot.txt`.

- **On the way out**, the sync API sanitizes pages, notes and calendar events again and strips secrets the caller may not see (`internal/plugins/syncapi/egress_sanitize.go`). `TestEgressSanitize_HandlersInvokeHelpers` lists the handlers; add a new one there.
- **Backup and campaign export stay unsanitized**, so nothing is lost. Leave `internal/app/export_adapters.go` and `internal/plugins/campaigns/export_handler.go` alone.

### `SafeIdent` convention

A table or column name put into SQL text goes through `database.SafeIdent`, which quotes it or returns an error. This holds for trusted input too, such as the output of `SHOW TABLES`.

### Logs

Never log an email address. Use `hashEmail()` (`internal/plugins/auth/loghash.go`).

## Production safety system

Before serving, `cmd/server/main.go` backs up when a migration is pending, migrates, and runs the health checks. A failed check stops the boot; the security audit only warns. The order, each check and how to add a smoke test: `internal/database/.ai.md`.

### When a PR needs boot verification

Boot the server and look for `health check passed` with `check=smoke_tests` when a PR touches:

- a query with `SELECT` and `Scan`, or a `repository.go`
- a migration, or `HealthCheckConfig.CriticalColumns`
- `cmd/server` or anything wired at startup in `internal/app`

```bash
make docker-up && go run ./cmd/server
```

Without Docker, `make test-db-up` starts a local MariaDB. If no database can run at all, check that `go build ./cmd/server/` passes and that `go run ./cmd/server` logs `starting Chronicle` and starts retrying the database. Say so in the PR, and leave the real boot to the operator before merge.

## CSS sub-layer naming

Plugin CSS layers use the public slug with hyphens (`@layer plugins { @layer foundry-vtt, calendar, maps, packages, settings }`). The Go package keeps its underscore (`foundry_vtt`).

## Tailwind JIT safelist for runtime-injected classes

Tailwind emits only class names it finds in source. A class added at run time by JS or HTMX (`.htmx-added`) needs a rule in `static/css/input.css` (preferred) or a safelist entry in `tailwind.config.js`. Add the selector to `tools/css-emissions.txt` so its loss fails the build.

## Plugin registration + per-plugin static assets

Each plugin with scripts, styles or a health check adds a `PluginRegistration` (`internal/app/plugins.go`) from `RegisterRoutes` in `internal/app/routes.go`:

- `Slug`: must equal the plugin's `PluginSlug`.
- `HealthCheck`: optional.
- `StaticFS`: the plugin's embedded `static/` folder, served at `/static/plugins/<slug>/`.
- `Widgets`: `{Name: "<data-widget name>", Scripts: []string{"js/helper.js", "js/widget.js"}}`, with the script that registers the widget last.

Migrations are registered separately (rule 6 above).

Widget scripts load on sight (ADR-063): `boot.js` fetches them the first time the mount appears. A widget under `static/js/widgets/` goes in `coreWidgets` (`internal/app/routes.go`). Do not add a feature script to `base.templ`; it is for the page shell and for what Alpine needs before it starts. `TestEveryPageScriptBudget` caps what every page loads. A PR that passes the cap raises it and says why.

## Static asset URLs go through `layouts.AssetURL`

```templ
<script src={ layouts.AssetURL("/static/js/boot.js") } defer></script>
```

A bare `src="/static/…"` fails `TestTemplatesUseAssetURL`. `AssetURL` adds a content digest (`?v=`), and `middleware.StaticCache` caches only those requests for a year. Without it, a browser can pair a new page with old CSS after a deploy, and elements lose their styling.
