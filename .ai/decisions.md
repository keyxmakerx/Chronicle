# Architecture Decision Records

Longer earlier versions of these ADRs: https://github.com/keyxmakerx/Chronicle/blob/ef034a20/.ai/decisions.md

<!-- ====================================================================== -->
<!-- Category: Semi-static (APPEND-ONLY)                                      -->
<!-- Purpose: Records WHY decisions were made. Prevents revisiting settled     -->
<!--          questions. ADR numbers and heading lines are never reused,       -->
<!--          renumbered or removed — code cites them. A record's body may     -->
<!--          be tightened for length, and its status line updated, but its    -->
<!--          decision and rules must not change meaning.                     -->
<!-- Status line: one line right under the heading — Accepted |               -->
<!--   Accepted; amended by ADR-NNN | Superseded by ADR-NNN | Moot (reason).   -->
<!-- Update: Append a new record when a significant decision is made.         -->
<!-- Template: See .ai/templates/decision-record.md.tmpl                      -->
<!-- ====================================================================== -->

---

## ADR-001: Three-Tier Extension Architecture (Plugins, Modules, Widgets)

**Status:** Accepted

**Context:** Extensions come in three fundamentally different shapes: full feature apps, read-only content packs, and reusable UI pieces. A flat structure conflates them and makes naming ambiguous.

**Decision:** Three tiers:
- **Plugins** (`internal/plugins/`): feature apps with handler/service/repo/templates. Core plugins (auth, campaigns, entities) are always enabled; optional ones (maps, timeline) are enabled per campaign.
- **Systems** (`internal/systems/`): read-only game-system content packs (reference data, tooltips), installed via the package manager.
- **Widgets** (`internal/widgets/`): reusable UI blocks that mount to the DOM and fetch their own data.

**Consequences:**
- Dependencies flow one direction only: Plugins may use Widgets; Widgets are self-contained.
- Each tier has its own directory-structure template.

---

## ADR-002: MariaDB Over PostgreSQL

**Status:** Accepted

**Context:** The original spec called for PostgreSQL, but the deployment target and user infrastructure use MariaDB.

**Decision:** MariaDB via `database/sql` + `go-sql-driver/mysql`. No ORM.

**Consequences:**
- No JSONB — use MariaDB `JSON` columns, validated on write.
- No `tsvector` — use `FULLTEXT` indexes.
- No `gen_random_uuid()` — generate UUIDs in Go (`uuid.New()`).
- `?` placeholders, not `$1`.

---

## ADR-003: Hand-Written SQL Over ORM or sqlc

**Status:** Accepted

**Context:** GORM hides N+1 queries and is hard to optimize; sqlc's MySQL support is immature.

**Decision:** Hand-written SQL in repository files, one repository per aggregate root.

**Consequences:**
- Full control over query performance; more verbose but explicit.

---

## ADR-004: HTMX + Templ Over SPA Framework

**Status:** Accepted

**Context:** The frontend needs interactivity without a Node.js build chain.

**Decision:** Server-side rendering with Templ + HTMX; Alpine.js for client-only interactions.

**Consequences:**
- No JSON API is needed for the UI (HTMX speaks HTML).
- Every handler checks `HX-Request`/`HX-Boosted` (`middleware.IsHTMX`) for fragment vs. full page.

---

## ADR-005: PASETO v4 Over JWT

**Status:** Moot (no PASETO tokens are issued: sessions are random tokens held in Redis).

**Context:** Sessions and API auth need secure tokens; JWT allows algorithm-confusion and `none`-algorithm attacks.

**Decision:** PASETO v4 for all tokens.

**Consequences:**
- No algorithm-confusion attacks (PASETO mandates algorithms per version).
- Less library support than JWT, but Go has solid PASETO libraries.

---

## ADR-006: Go Binary Serves HTTP Directly (No Nginx)

**Status:** Accepted

**Context:** The deployment target (Cosmos Cloud) provides its own reverse proxy, TLS and DDoS protection.

**Decision:** Echo serves HTTP directly; no nginx/caddy in the container.

**Consequences:**
- Single-process container, simpler Dockerfile, faster startup.
- No exposed ports in docker-compose — routing happens at the proxy.

---

## ADR-007: Configurable Entity Types with JSON Fields

**Status:** Accepted

**Context:** Users need custom entity types and fields, not a fixed set.

**Decision:** Entity types are stored in the DB with a `fields` JSON column defining field definitions, driving both edit forms and profile display.

**Consequences:**
- Owners add/remove/reorder fields per entity type per campaign, and add new entity types, without code changes.
- JSON queries are less performant, but entity-type defs are small and cached.

---

## ADR-008: Game Systems as Read-Only Modules

**Status:** Accepted

**Context:** Users want D&D 5e, Pathfinder, Draw Steel reference content as tooltips and pages, without mixing it into user content.

**Decision:** Game systems are "Modules" — a tier separate from Plugins. They ship static data, provide a tooltip API, and render reference pages. Read-only, enabled/disabled per campaign.

**Consequences:**
- Reference data ships with the Docker image; a module's structure is simpler than a plugin's (no service/repo).
- @mentions can reference both campaign entities and module content.
- Must only include SRD/OGL content.

---

## ADR-009: Dual Permission Model (Action vs Content Visibility)

**Status:** Accepted

**Context:** A site admin managing campaigns (delete, force-transfer) should not be spoiled by GM-only content just because they administer the site, especially when the same person also plays in that campaign.

**Decision:** Two distinct permission concepts:
1. **Action permissions** — "can this user perform admin actions?" Checks the `users.is_admin` flag; admin actions go through `/admin` routes only.
2. **Content visibility** — "what content can this user see?" Uses the actual `campaign_members.role` value. No admin bypass for content.

An admin who has not joined a campaign has `MemberRole=RoleNone` (no content access) but can still use the admin panel. Role levels: Player (1) < Scribe (2) < Owner (3); Admin is site-wide, not a campaign role. `RequireRole(min)` checks `MemberRole >= min`.

**Consequences:**
- Admins can play campaigns without spoilers; admin operations stay in `/admin` routes.
- Campaign routes never check `is_admin`, only membership role.

---

## ADR-010: SMTP Password Encryption with AES-256-GCM

**Status:** Accepted

**Context:** The SMTP password must be stored at rest and never returned to the UI.

**Decision:** AES-256-GCM with a key derived from `SHA-256(SECRET_KEY)`; nonce prepended to ciphertext. Decrypted only at send time, never cached. The UI shows `HasPassword: bool` only. An empty password on update keeps the existing one.

**Consequences:**
- No password recovery by design — `SECRET_KEY` rotation makes the stored password unrecoverable; the admin re-enters it.
- If `SECRET_KEY` leaks, the SMTP password is compromised — an accepted tradeoff for self-hosted deployments.

---

## ADR-011: Sidebar Customization via Campaign JSON Column

**Status:** Accepted

**Context:** Owners want to reorder and hide entity types in the sidebar per campaign.

**Decision:** Store sidebar configuration as JSON in `campaigns.sidebar_config` (`entity_type_order`, `hidden_type_ids`); `LayoutInjector` applies it before render. Owner-only; a client-side drag-to-reorder widget auto-saves via PUT.

**Consequences:**
- Malformed JSON falls back to the default `sort_order`.

---

## ADR-012: Entity Type Layout Builder with JSON Column

**Status:** Accepted

**Context:** Entity profile pages need per-type customizable section layouts.

**Decision:** Store layout config as JSON in `entity_types.layout_json`: sections with key/label/type/column (`"left"`/`"right"`) properties; section types are `"fields"`, `"entry"`, or `"posts"`. A client-side two-column drag-and-drop widget edits it.

**Consequences:**
- Sections are validated server-side (valid types/columns, unique keys); a default layout is auto-generated from field definitions when empty.
- The entity show page renders from `layout_json` via `BlockRegistry` + `DefaultLayout()`/`CharacterLayout()`, consumed by `show.templ`.

---

## ADR-013: Pessimistic Locking for Shared Notes

**Status:** Accepted

**Context:** Any campaign member can edit a shared note; without concurrency control, simultaneous edits overwrite each other.

**Decision:** Pessimistic edit locking with 5-minute auto-expiry. A client acquires a lock via `POST /lock`, keeps it alive with a 2-minute heartbeat, and stale locks (no heartbeat for 5 minutes) are reclaimed by the acquisition query itself. Owners can force-unlock any note. Private (non-shared) notes skip locking entirely — only the owner ever edits them.

**Consequences:**
- Only one user edits a shared note at a time; lock state lives on the note row (`locked_by`, `locked_at`).
- Stale locks self-heal via the age check; no cleanup job needed.

---

## ADR-014: Snapshot-on-Save Version History for Notes

**Status:** Accepted

**Context:** Users need to recover previous note versions, especially under shared editing.

**Decision:** A version snapshot is created before every content-changing operation (update, restore). Snapshots store title, content blocks, entry JSON and HTML. Maximum 50 versions per note, oldest auto-pruned; version-creation errors are swallowed since version tracking is non-critical.

**Consequences:**
- Storage grows linearly but is bounded at 50; restore is snapshot-then-apply.

---

## ADR-015: Maps with Percentage Coordinates and Leaflet CRS.Simple

**Status:** Accepted

**Context:** Marker positions must stay correct independent of the uploaded background image's pixel resolution.

**Decision:** Store marker coordinates as percentages (0–100, both axes). Use Leaflet.js with `CRS.Simple` for a non-geographic coordinate system; Leaflet converts percentage to pixel space at render time from the image dimensions stored on the map record. Multiple maps per campaign (unlike calendar's 1:1).

**Consequences:**
- Markers are resolution-independent; the image can be swapped for a different size.
- Leaflet loads from CDN per-page, not globally. Draggable markers PUT silently on dragend.

---

## ADR-016: Inline Secrets via TipTap Mark Extension

**Status:** Accepted; amended by ADR-070

**Context:** GMs need inline secret text within entity entries, visible only to Owner/Scribe. It must be stripped server-side, not just hidden with CSS — CSS-only hiding still ships the HTML to the client, visible in devtools.

**Decision:** A TipTap `secret` mark renders `<span data-secret="true" class="chronicle-secret">`, built by extending `TipTap.Underline` (the vendored bundle exports no raw `Mark` class). `internal/sanitize/` strips it server-side: `StripSecretsHTML()` (regex over the span) and `StripSecretsJSON()` (recursive ProseMirror tree walk), applied in the entry-read handler whenever `role < RoleScribe`.

**Consequences:**
- Secret content never reaches players, in either JSON or HTML.
- The Bluemonday whitelist allows `data-secret` on `<span>`; edit mode shows an amber background + eye-slash indicator for owners/scribes.

---

## ADR-017: Add 'plugin' to Addon Category ENUM

**Status:** Accepted

**Context:** `addons.category` had three values (`module`, `widget`, `integration`); Calendar and Maps are architecturally Plugins, but early seed data miscategorized them as `widget`. Later migrations inserting `category='plugin'` failed with a MariaDB truncation error.

**Decision:** Add `plugin` as a fourth ENUM value; UPDATE (not INSERT) the existing seed rows; add a `CategoryPlugin` Go constant and migration SQL validation tests.

**Consequences:**
- The category ENUM has four values: `plugin`, `module`, `widget`, `integration`.
- Reverting the ENUM requires no rows use `plugin`. `internal/database/migrate_test.go` catches invalid ENUM values at `make test` time.

---

## ADR-018: D3.js for Timeline Visualization

**Status:** Accepted

**Context:** The timeline plugin needs zoom/pan/drag, time scales, and swim-lanes; Leaflet.js (already used for maps) is geographic/tile-based and unsuited to a time axis.

**Decision:** D3.js v7, loaded from CDN per-page (not bundled globally), for SVG-based rendering, `d3.zoom`, and `d3.scaleLinear` time axes.

**Consequences:**
- SVG gives full CSS control, accessibility and crisp text at any zoom level.
- Fantasy calendar dates work naturally by converting to fractional years for `d3.scaleLinear` positioning.

---

## ADR-023: Sessions-Calendar Integration and RSVP Email System

**Status:** Accepted

**Context:** Sessions were a standalone plugin with their own sidebar link and addon toggle; users expected sessions on the calendar, especially real-life-mode calendars, with RSVP from there.

**Decision:**
- Sessions require the calendar addon — no separate "sessions" toggle, no separate sidebar link; sessions open from the calendar's dice icon and Sessions button.
- Sessions display on real-life calendar grids as chips with an inline RSVP modal (Going/Maybe/Can't).
- Recurring sessions: weekly, biweekly, monthly, or a custom N-week interval, stored on the sessions table.
- RSVP by email: `SendHTMLMail` sends multipart/alternative invitations with single-use, 7-day tokens for accept/decline without login.
- `RequireAddon` middleware gates the calendar, maps, sessions, timeline and media-gallery route groups on `AddonService.IsEnabledForCampaign`.
- Session dates render via `FormatScheduledDate()` (`"Mon, Jan 2, 2006"`), not raw ISO 8601.

**Consequences:**
- Disabled addons 404/redirect at the route level, not just a hidden sidebar link.
- `session_rsvp_tokens` cascades on its session FK.

---

## ADR-019: Manifest-Driven Module Framework

**Status:** Accepted

**Context:** The module system was a hardcoded registry of three coming-soon modules with no runtime infrastructure, auto-discovery, or validation.

**Decision:**
1. **manifest.json** — each system declares id, name, version, author, license, categories, API version, entity presets.
2. **SystemLoader** scans `internal/systems/*/manifest.json` and package-installed systems at startup; invalid manifests log a warning without failing startup.
3. **Module interface** is sandboxed: `Info()`, `DataProvider()`, `TooltipRenderer()` — a module can only serve data through these.
4. **DataProvider interface**: `List(category)`, `Get(category, id)`, `Search(query)`, `Categories()`, returning `ReferenceItem` structs.
5. A global `Init()` runs once at startup and populates the singleton registry.

**Consequences:**
- Auto-discovery replaces manual registry maintenance; the admin modules page shows manifest metadata.
- Module slugs are added to `installedAddons` for per-campaign enable/disable.

---

## ADR-020: JSON-File DataProvider with Factory Registry

**Status:** Accepted

**Context:** ADR-019's Module/DataProvider interfaces need a concrete implementation and HTTP handlers, without a circular import between the loader (`modules/`) and module subpackages (`dnd5e/`).

**Decision:**
1. **JSONProvider** — a generic DataProvider that loads `data/*.json` from a module directory (filename stem = category slug) into memory at startup, with case-insensitive search over Name/Summary/Tags.
2. **Factory registry** — modules call `modules.RegisterFactory(id, fn)` in their package `init()`; the loader invokes registered factories during `DiscoverAll()`. `app/routes.go` blank-imports each module (`_ "modules/dnd5e"`) to trigger registration, avoiding the circular import.
3. **Dynamic addon middleware** — module routes use `/campaigns/:id/modules/:mod`, reading `:mod` at request time and checking `addonSvc.IsEnabledForCampaign()` dynamically instead of one route group per module.

**Consequences:**
- A new module needs only manifest.json, data/*.json, an `init()` factory registration, and a blank import in `app/routes.go`.
- Module content appears in entity @mention search when its addon is enabled; `TooltipAPI` renders via the module's `TooltipRenderer`.

---

## ADR-021: Layered Third-Party Extension Strategy

**Status:** Accepted. All three layers are implemented in `internal/extensions/`.

**Context:** Chronicle's Plugins/Modules/Widgets are internal-only; users want to share content, widgets and eventually backend logic without forking. Research across other self-hosted platforms found only sandboxed subprocess/restricted-rendering approaches (Grafana, Shopify) truly isolate plugins; WASM via Extism/wazero is the most promising sandboxed approach for a Go backend.

**Decision:** Three incremental layers:
1. **Content Extensions** — declarative manifest.json + static assets (no code) distributed as zip archives, installed via the admin UI or `extensions/`. Extension data lives in a generic, namespaced extension-data table. No code execution; file types allowlisted.
2. **Widget Extensions** — browser-sandboxed JS that self-registers via `Chronicle.registerWidget()`, bundled inside content-extension zips. Sandboxed by same-origin policy; API calls go through `Chronicle.apiFetch()` (CSRF-protected); no direct filesystem/DB access.
3. **Logic Extensions** — backend logic compiled to WebAssembly, run via Extism + wazero (pure Go, no CGO). Capability-based security: no filesystem, network or database access except through host functions Chronicle explicitly exposes. Distributed as hash-verified `.wasm` files.

**Consequences:**
- Each layer ships independently; later layers don't block earlier ones.
- Manifest format and installer infrastructure are shared across all three.
- Extension signing (SHA-256 manifest checksums) is planned as defense-in-depth for all layers.

---

## ADR-022: WASM Runtime via Extism SDK + wazero

**Status:** Accepted

**Context:** Layer 3 of ADR-021 needs a concrete runtime for community-authored backend logic without direct database or filesystem access.

**Decision:** Extism Go SDK + wazero. Key points:
1. **Capability-based security** — a plugin manifest declares capabilities (`log`, `entity_read`, `calendar_read`, `tag_read`, `kv_store`, plus separate `entity_write`/`calendar_write`); the PluginManager exposes only the matching host functions.
2. **Per-plugin KV store** reuses the `extension_data` table under namespace `wasm_kv`, scoped by campaign + extension id.
3. **Async hook dispatch** — plugins register for manifest `hooks`; events dispatch fire-and-forget in goroutines, so a plugin failure never affects the triggering operation.
4. **Resource limits** — default 16 MB memory / 30s timeout per call, overridable up to 256 MB / 300s; fuel metering is wired but unlimited by default.
5. **Adapter interfaces** (EntityReader, CalendarReader, TagReader) decouple WASM host functions from concrete plugin implementations.

**Consequences:**
- Plugins are truly sandboxed: no filesystem, network or DB access except through declared host functions.
- Any WASM-target language can author a plugin; lifecycle (load/unload/reload) is centralized in the PluginManager.

---

## ADR-024: Extension Migration System (Dynamic Schema)

**Status:** Accepted

**Context:** The core migration pipeline (sequential numbered SQL files) has no mechanism for schema an installed extension needs, or for cleaning it up on removal, without touching the core migration sequence.

**Decision:** Extensions get a separate, per-extension migration system:
1. Core migrations stay as-is and always run.
2. Each extension's manifest declares a `migrations/` directory of numbered SQL files, tracked in `extension_schema_versions` keyed by `(extension_id, version)`.
3. Extension tables MUST be prefixed `ext_<slug>_` to prevent collisions and make cleanup trivial.
4. Lifecycle: install runs `up` migrations in order; uninstall runs `down` migrations in reverse then drops tracking rows and all `ext_<slug>_*` tables; disable/enable touch no schema.
5. Campaign deletion cascades extension data via FKs to `campaigns.id`; non-campaign-scoped data uses the existing `extension_data` table.
6. Extension migrations are validated before execution: only `CREATE`/`ALTER TABLE ext_<slug>_*` is allowed; no DDL on core tables.

**Consequences:**
- Extensions can define proper relational schemas when JSON blobs aren't enough, without risking core tables.
- Uninstalling an extension cleanly removes all its schema artifacts.

---

## ADR-025: Campaign Deletion Cascade and Cleanup

**Status:** Accepted

**Context:** Plain CASCADE left gaps on campaign deletion: media files were only `SET NULL` (orphaned on disk), `api_keys` had no FK at all, and extension-provisioned content needed its own cleanup path.

**Decision:** Campaign deletion becomes a multi-step service operation:
1. Query and delete campaign-scoped `media_files` from disk (main + thumbnails) before the SQL delete; avatars/backdrops (`campaign_id IS NULL`) are unaffected.
2. `api_keys` gets `FOREIGN KEY (campaign_id) ... ON DELETE CASCADE`; API request logs get `ON DELETE SET NULL` to keep the audit trail.
3. Extension-created rows cascade through their own `campaign_id` FKs (already required by ADR-024).
4. WASM plugins with in-memory state receive a `campaign.deleted` hook event to clear caches.
5. Uploaded extensions enabled only for the deleted campaign are flagged for background uninstall if no other campaign uses them.

**Consequences:**
- Deletion is slightly slower (disk I/O) but leaves no orphaned data; API keys are properly invalidated.
- The media `CleanupOrphans()` becomes a safety net, not the primary mechanism.

---

## ADR-026: Admin Data Hygiene Dashboard

**Status:** Accepted

**Context:** The database accumulates orphaned data over time (media without campaigns, API keys pointing at deleted campaigns, orphaned extension records); admins need visibility and guarded cleanup, not silent automated deletion.

**Decision:** `/admin/data-hygiene` page with:
- Read-only orphan-detection scans: campaign-less non-avatar/backdrop media, on-disk files with no DB record, API keys referencing deleted campaigns, orphaned extension provenance and `ext_*` tables, notes for deleted campaigns.
- Safety guardrails: a referenced media file, an extension still enabled somewhere, or a still-existing campaign's keys cannot be purged; every action previews its effect and logs to `security_events`.
- Manual, admin-only, confirmation-required cleanup actions (purge orphaned media / stale files / orphaned API keys; run the media orphan scan with a dry-run option).
- No automated/scheduled cleanup — every action is admin-initiated.

**Consequences:**
- Admins get full DB/filesystem health visibility with no risk of unattended deletion; complements ADR-025's cascade as a catch-all.

---

## ADR-027: RequireAddon Middleware Fail-Open on DB Errors

**Status:** Accepted

**Context:** `RequireAddon` checks whether an addon is enabled for a campaign before allowing its routes; a DB failure must fail open or closed.

**Decision:** `RequireAddon` fails open — if the addon-check query fails, the request is allowed through, since a DB outage breaks every downstream service call anyway and fail-closed just turns a 500 into a less-informative redirect/404. `RequireAddonAPI` (API v1 routes) fails closed instead, since programmatic callers can retry on 503. `Handler.isAddonEnabled()` in entity search follows the same fail-open convention, skipping addon-specific results rather than failing the whole search.

**Consequences:**
- During DB outages a disabled addon's routes may briefly appear reachable; acceptable because the underlying service calls fail anyway.

---

## ADR-028: Plugin-Isolated Database Schema Architecture

**Status:** Accepted; amended by ADR-030

**Context:** 63 sequential migration files mixed core and plugin tables; a bad plugin migration crashed the whole app and left the DB dirty. Plugin failures needed to stop breaking the app, and user-installable extensions needed safe schema isolation.

**Decision:** Two-tier schema system:
- **Tier 1 (Core):** a single baseline migration (`db/migrations/000001_baseline`) with all core tables, run via golang-migrate; failure is fatal.
- **Tier 2 (Plugins):** each built-in plugin has its own `migrations/` directory (`internal/plugins/<name>/migrations/`), run via `RunPluginMigrations()` after core; failure disables only that plugin (tracked in `PluginHealthRegistry`), and routes are conditionally registered on `IsHealthy()`, with a "Feature unavailable" banner shown for degraded plugins.

Version tracking uses `plugin_schema_versions` (separate from `extension_schema_versions`, used by user-installed extensions). SQL validation is skipped for trusted built-in plugins but enforced for user extensions via `ValidateExtensionSQL()` + the `ext_<slug>_` prefix.

**Consequences:**
- Plugin schema failures degrade gracefully instead of crashing the app; each plugin's schema versions independently.
- Cross-plugin FK dependencies require ordered plugin migration execution (e.g. calendar before sessions/timeline).
- Fresh DB only — no backward compatibility with the old 63-migration sequence.

---

## ADR-029: Features Page Consolidation (Plugin Hub + Addon Settings → Single Page)

**Status:** Accepted

**Context:** Feature management was split across a read-only Plugin Hub (`/campaigns/:id/plugins`, visible to all members) and an owner-only Addon Settings page — confusing, and non-owners couldn't tell what was enabled.

**Decision:** Consolidate into one Features page at `/campaigns/:id/plugins`: all members see the card grid with enable/disable status; owners get inline toggle buttons on each card. The old `/addons/settings` route, handler and template are removed; the `/addons/fragment` route remains for the Customization Hub. Toggle forms carry `redirect_to=plugins`.

**Consequences:**
- Single source of truth for feature management; future per-addon enhancements have one target page.

---

## ADR-030: Embed Plugin Migrations via Go embed.FS

**Status:** Accepted; amends ADR-028

**Context:** ADR-028's per-plugin `migrations/` directories were read via `os.Stat`/`os.ReadDir` on real filesystem paths, which worked in dev (CWD = project root) but failed silently in Docker — the runtime image never copies plugin migration directories, so every plugin looked "healthy with 0 migrations": no tables were created, and entity pages crashed.

**Decision:** Embed plugin migration SQL in the binary via `embed.FS`:
- Each plugin package gets an `embed.go` exporting `MigrationsFS embed.FS` (`//go:embed migrations/*.sql`).
- `PluginSchema.MigrationsDir` (string) is replaced by `MigrationsFS` (`fs.FS`); migration parsing reads from `fs.FS`.
- `RegisteredPlugins()` moved from `database` to `cmd/server/main.go` to avoid an import cycle (database can't import plugin packages), using `fs.Sub` to strip the `migrations/` prefix.
- `PluginSchemas` is stored on `App` and passed to the Database Explorer for on-demand re-migration from the admin panel.

**Consequences:**
- Migrations work regardless of working directory or Dockerfile changes.
- Every plugin with migrations must have an `embed.go` exporting `MigrationsFS`.

---

## ADR-031: Auto-Register Game Systems as Addons from Manifests

**Status:** Accepted

**Context:** Game-system addon definitions were hardcoded in `addons.builtinAddons`, so adding a system required both its manifest/data files and a matching `addonDef` entry — blocking self-service system creation.

**Decision:** `systems.AddonInfos()` returns addon metadata for every discovered, available system from its manifest; `addons.RegisterSystemAddon()` appends it to `builtinAddons` and marks it installed. App wiring calls these after `systems.Init()` and before `SeedInstalledAddons()`. The three hardcoded system entries are removed.

**Consequences:**
- New game systems appear as addons automatically, whether from `internal/systems/`, the package manager, or a custom upload.
- `dnd5e`'s blank import in `main.go` is still needed for its custom tooltip renderer; pure-data systems need no import.

---

## ADR-032: Sidebar Navigation Overhaul — Pure Folders & Unified Items

**Status:** Accepted

**Context:** Sidebar folders were entities with `is_folder=TRUE`, polluting search; addon links were hardcoded in `app.templ`; there was no tag filtering or lazy loading for large campaigns; favorites were localStorage-only.

**Decision:**
- **Pure folders:** a new `sidebar_nodes` table holds organizational folders with zero entity records. Entities get `parent_node_id` (mutually exclusive with `parent_id`); `is_folder` is removed from entities.
- **DB-backed favorites:** a new `entity_favorites` table (per-user, per-campaign) replaces localStorage, with toggle/list endpoints and an in-memory client cache.
- **Unified sidebar model:** `SidebarConfig.Items` holds all sidebar content (dashboard, addons, categories, sections, links) in one owner-ordered array; when absent, the legacy format still renders. One sidebar layout editor replaces the separate category-order and custom-links editors.
- **Large-campaign support:** `?tags=` query filtering (AND-logic), lazy loading at 50 entities/page via IntersectionObserver, multi-select bulk move, and a collapsible Manage section.

**Consequences:**
- Folders no longer create entity records or pollute search; favorites persist across devices.
- The dual-parent model (`parent_id` vs `parent_node_id`) requires care to keep mutually exclusive in queries and the reorder service.

---

## ADR-033: Startup Health Check System

**Status:** Accepted

**Context:** An unapplied migration (adding `archived_at`/`join_code` to campaigns) caused runtime errors because repository queries already referenced the new columns — Chronicle had no proactive detection of schema drift or misconfiguration at startup.

**Decision:** `internal/database/healthcheck.go` runs after `RunMigrations()` and before route registration, with five checks: migration version (dirty-state detection), critical columns present (via `information_schema`), DB connectivity + pool-utilization warning, a security audit (weak/default DB password, HTTP BaseURL, overprivileged DB grants, world-writable `schema_migrations`), and a pre-migration `mysqldump` backup (silently skipped if unavailable). The server exits with `os.Exit(1)` on any failed check.

**Consequences:**
- Schema drift is caught before the first request; the DB is backed up before destructive migrations.
- Adds ~100ms to startup; the mysqldump dependency is optional.

---

## ADR-034: Asymmetric Corner Bleed CSS Effect System

**Status:** Accepted

**Context:** Chronicle needed one cohesive, distinctive visual language for interactive elements across the whole UI.

**Decision:** A CSS pseudo-element (`::after` for buttons, `::before` for sidebar nav, to avoid clashing with the icon-only tooltip's `::after`) with stacked `linear-gradient` backgrounds: right edge strongest, bottom heavier than top, bottom-right corner heaviest. Click/active state expands all corners to full width with a 0.2–0.3s transition; a `.btn-pressed` JS class (added on `mousedown`, removed 300ms after `mouseup`, in `boot.js`) adds a tactile linger. Applied across all six button variants and sidebar nav in `static/css/input.css`.

**Consequences:**
- One unified effect, pure CSS except the 300ms linger script; glow is suppressed in icon-only sidebar mode.

---

## ADR-035: Operator Backup as POSIX Shell Script + Make Target

**Status:** Accepted; partly reversed by ADR-036

**Context:** Chronicle needed an operator-runnable backup mechanism. The existing in-process `PreMigrationBackup` covered only a boot-time DB dump and was silently disabled in production because the runtime image didn't ship `mysqldump`; there was no on-demand path, no media/Redis coverage, and no manifest pairing.

**Decision:** `scripts/backup.sh` / `scripts/restore.sh`, invoked via `make backup` / `make restore` / `make backup-check` / `make backup-list`, run inside the chronicle container (or standalone on bare metal). POSIX `sh` (Alpine's `ash`; no bashisms), `set -eu`. Exit codes: `0` success, `1` operator error, `2` precondition failure, `3` backend tool failure. A manifest pairs DB + media + redis artifacts with sha256, Chronicle version and migration version, so restore can refuse a mismatched set. Restore is a sysadmin-only operation — no admin-UI path (reversed by ADR-036).

**Consequences:**
- Operators can update backup logic without rebuilding the image.
- The Dockerfile runtime stage installs `mariadb-client` + `gzip` (~+15MB), which also makes the in-process `PreMigrationBackup` actually work in production.
- Two retention systems coexist by filename prefix: `BackupMaxAge` (hardcoded 7d) for pre-migration files, `BACKUP_RETENTION_DAYS` (default 7d) for operator-script artifacts.

---

## ADR-036: Admin UI for Backup and Restore

**Status:** Accepted; partly reverses ADR-035's sysadmin-only restore stance

**Context:** ADR-035 deferred a web UI on the grounds that restore is destructive enough to want shell-session friction — but operators without host shell access had no realistic recovery path.

**Decision:** Two admin-only plugins:
- `internal/plugins/backup` — `/admin/backup` lists `BACKUP_DIR` artifacts and runs `scripts/backup.sh` synchronously (20-minute timeout).
- `internal/plugins/restore` — `/admin/restore` lists parsed manifests; each row requires typing the literal word `RESTORE` before running `scripts/restore.sh --manifest <path> --yes --force` (30-minute timeout).

On top of `RequireSiteAdmin` + CSRF: an in-process single-flight lock (concurrent requests get 409, never silently coalesced); per-IP rate limits (backup 2/hour, downloads 20/hour, restore 1/hour); every shell-out runs in its own process group so cancel kills all descendants; stdout/stderr capped at 64 KB ring buffers; every filename parameter is validated against `BACKUP_DIR` by basename and prefix (restore additionally requires `chronicle_manifest_*.txt`); restore requires `confirm=RESTORE` in the body, mirroring the script's interactive prompt.

**Consequences:**
- Admins can recover without shell access; `make restore` remains the in-shell escape hatch.
- The UI does not auto-snapshot before a restore — the operator owns that step (the in-process pre-migration backup gives some protection).

---

## ADR-037: Pre-migration backup symmetry with operator backups

**Status:** Accepted; refines ADR-035 and ADR-036

**Context:** `PreMigrationBackup` captured only the database, failed open silently when `mysqldump` was missing (migrations proceeded with no rollback), and stamped no schema version in its filename.

**Decision:** Extend `PreMigrationBackup` to produce output interchangeable with `scripts/backup.sh`: the same artifact prefixes (`chronicle_pre_migrate_db_*.sql.gz`, `_media_*.tar.gz`, `_redis_*.rdb`) and manifest format (`chronicle_pre_migrate_manifest_*.txt`, with `chronicle_version`, `migration_version`, per-artifact sha256+size), plus one distinguishing `chronicle_pre_migrate=1` line. A `BACKUP_REQUIRED=1` env var makes any artifact failure abort startup before migrations apply (default stays fail-open). Artifacts are written atomically (`<file>.partial` renamed only after sha256+size verification), mode `0600`, and a zero-byte artifact is treated as a capture failure.

**Consequences:**
- Pre-migration snapshots are first-class restorable artifacts: `scripts/restore.sh --manifest chronicle_pre_migrate_manifest_<TS>.txt` and the admin restore UI both work with them.
- `redis-cli` is a soft dependency — present, Redis (sessions only) is snapshotted; absent, it's skipped with a debug log.

---

## ADR-038: Widget bindings — polymorphic, FK-free association table

**Status:** Accepted; amended (integrity rests on two mechanisms, not three)

**Context:** The widget-binding framework maps a host (entity / entity-type / dashboard) to a data instance (a calendar / map / timeline) per widget type. A hard FK is impossible: `instance_id` references a different, plugin-owned table depending on `widget_type`, and core migrations run before plugin migrations, so a binding table can't FK into them.

**Decision:** `widget_bindings(id, campaign_id, host_type, host_id, widget_type, instance_id, …)` is polymorphic and FK-free on both `host_id` and `instance_id`. `host_type`/`widget_type` form an immutable, append-only namespace validated in app code, not a DB enum. The exclusive-arc and join-table-per-type alternatives were rejected: both buy referential integrity at the cost of a migration for every new widget type, which is exactly the hardcoding this framework exists to abolish.

Because there is no DB-enforced integrity, the application is the only backstop, enforced as an AND of three mechanisms:
1. A per-plugin delete hook (`Service.OnInstanceDeleted`) that owning plugins call when an instance is deleted.
2. An always-on render-time orphan guard (`Resolve` validates every candidate via `WidgetType.InstanceExists`, which also enforces campaign scope, and skips/sweeps dead bindings).
3. A periodic campaign integrity sweep (`Service.Sweep`). *(Amended: see below.)*

Campaign scope is pushed down to the repository signature (an unscoped read is unrepresentable) and checked on both `host_id` and the resolved `instance_id`.

**Consequences:**
- New widget types need no migration; integrity depends on the two mechanisms in place (the delete hook and the render-time guard) staying in place.

**Amendment:** Mechanism 3 is not part of the design as built. `Service.Sweep` exists as a callable function but nothing in production calls it, and Chronicle has no job runner (scheduler, boot pass or admin action) to run it from. Integrity rests on mechanisms 1 and 2 alone: an orphaned binding is skipped, and deleted, when `Resolve` next reaches it, so it never renders. Bindings nobody resolves again, and rows whose `host_id` host is gone (the package cannot check host existence without inverting plugin isolation), stay in the table as inert rows. A real sweep is added only when there is a place to run it.

---

## ADR-039: Player Character Claiming — Owner-Toggleable Addon + Per-Type Claimable Flag

**Status:** Accepted

**Context:** Chronicle needs bidirectional player-character binding for Foundry sync and campaign management: a GM must know which player owns which character, and a player must be able to claim an unclaimed one. The feature must be opt-in and extensible to more than one character-shaped type.

**Decision:** Three-part design:
1. **Owner-toggleable addon** (`player-character-claiming`): gates creating a "Player Character" sub-type (`preset_category == "player_character"`) and all claiming UI (claim button, owner roster, claimable toggle).
2. **Per-type claimable flag** (`entity_types.claimable BOOLEAN NULL`): when set, the Owner's choice is authoritative; when NULL, the legacy heuristic applies (`preset_category "character"` or slug `*-character`), so existing campaigns keep working without reconfiguration. New types default to claimable=true when the addon is on.
3. **Dedicated PC sub-type + legacy fallback**: new campaigns can use the explicit "Player Character" sub-type; existing campaigns keep claiming on their existing "Character" type via the heuristic. Neither path overwrites the other.

Distinct audit actions (`entity.claimed`, `entity.owner_changed`) record the claiming player and character name. The Foundry sync module, when it detects the addon is on, maps player-owned PC actors to the PC sub-type and auto-claims them without operator configuration.

**Consequences:**
- No migration is required for existing campaigns to keep working; per-type control avoids forcing every character-shaped entity (NPCs, companions) into claimability.

---

## ADR-040: Dynamic-surface frame — a system-agnostic Widget, not a hardcoded sheet

**Status:** Accepted

**Context:** The operator wants a dynamic UI — a mini surface that promotes into a full-screen sheet with expandable boxes, overlays and drill-downs — applied first to the character sheet, later the rulebook.

**Decision:** One reusable, system-agnostic frame in the Widget tier (`Chronicle.surface`, `static/js/widgets/dynamic_surface.js`): a motion-preset library, an overlay stack, an expand/collapse box, a memoized data provider, a mini→full `launch`, and a schema-driven `mount`. The frame owns motion and structure; a System supplies box bodies via `registerBox(name, fn)` and never writes animation code. Built on the existing motion tokens (`--ease/-dur/-elev-*`) plus a new `--surface-*` contract; all presets collapse to a fade under `prefers-reduced-motion`. No new tables — surfaces ride a declarative schema; per-user view-state uses localStorage.

**Consequences:**
- Chronicle owns the template; any System or plugin fills it, for any game system.

---

## ADR-041: `character_surface` as a layout BLOCK + the default for player-character types

**Status:** Accepted

**Context:** Player characters should open the dynamic sheet by default while staying editable in the existing layout customizer.

**Decision:** Register the surface as a normal entity-page layout block (`character_surface`, `Contexts:["template"]`, `Singleton`) whose renderer emits a `data-widget="dynamic-surface"` container with the entity's data seeded inline. `CharacterLayout()` (block + permissions) becomes the default layout for `isPlayerCharacterType` types in `CreateEntityType`, instead of `DefaultLayout()` — applied only to newly created PC types, never rewriting existing customized layouts. The description box mounts the same role-aware `editor` widget the standard `entry` block uses, so GM-only secrets aren't leaked by inlining `EntryHTML`.

**Consequences:**
- Because it's a registry-driven block, owners compose/rearrange it like any other block — no separate "sheet editor."

---

## ADR-042: Cross-plugin section injection — `NPCSectionProvider`

**Status:** Accepted

**Context:** The unified Characters page (core `entities` plugin) must render an NPCs/Monsters section owned by the `npcs` addon, without `entities` importing `npcs` (rule 8) or duplicating NPC logic.

**Decision:** `entities` defines an `NPCSectionProvider` interface returning a `templ.Component`; `npcs.Handler.NPCSection` structurally satisfies it and is injected via `entityHandler.SetNPCSectionProvider(npcHandler)` at app wiring. `npcs` renders its own section and `entities` slots it in when the `npcs` addon is on. The standalone `/npcs` gallery page now redirects into this.

**Consequences:**
- Keeps domain ownership in `npcs` and the dependency direction one-way (npcs→entities); any addon can contribute a section to a core page this way.

---

## ADR-043: Extension Settings / Onboarding framework (`SetupProvider`)

**Status:** Accepted

**Context:** Enabling an addon fired silent lifecycle hooks (`ApplySystemPresets`, `ApplyAddonEnableEffects`) that hid real decisions inside boot automation, producing the duplicate-player-character-category artifact (ADR-044). The owner wanted each extension to own a visible settings/onboarding page.

**Decision:** A Go `SetupProvider` interface + slug-keyed registry in the `addons` plugin, supplying `RunChecks` (health/QOL findings with a severity), `Questions` (onboarding inputs) and `Apply` (idempotent). A generic handler + three Templ components render any provider as a full page or a modal overlay. Concrete providers live in the app layer and are wired via `addonService.RegisterSetupProvider(...)` in `app/routes.go`, so `addons` never imports `entities`/`systems`. Per-campaign setup state (`{completed, dismissed, answers}`) persists under `campaign_addons.config_json["setup"]` — no new table. The Extensions hub shows a "Setup" badge + "Open setup" button when `NeedsSetup` is true.

**Consequences:**
- Enabling stays safe (idempotent effects like `EnsurePlayerCharacterType` still run) while destructive/ambiguous choices move into an owner-driven wizard; new providers need zero template changes.

---

## ADR-044: PC duplicate reconciliation moves from boot migration → owner-triggered Apply

**Status:** Accepted; amended after a production incident (see the migration-safety rule below); extended by ADR-045 and ADR-050.

**Context:** A campaign could end up with both a generic "Player Characters" type and a game system's own character type (e.g. Draw Steel's "Heroes") — an enable-ordering artifact. The one-time, guarded boot migration `000030_consolidate_player_character_duplicate` auto-merges the unambiguous case (exactly one of each) on deploy.

**Decision:** Keep migration `000030` permanently — it is applied in production and is idempotent/guarded. Additionally, an owner-triggered service method (`entities.MergeDuplicatePlayerCharacterType` + repo `MoveEntitiesAndDeleteType`, one transaction), surfaced on the player-character extension settings page (ADR-043), handles what the one-time migration doesn't: ambiguous campaigns (more than one of either type — returns a human-readable error) and duplicates that arise after the migration ran. It classifies the unambiguous pair by `preset_category`/`slug`/`is_default` only, moves the generic type's entities onto the system type (claims follow via `entities(id)`), and deletes the emptied generic type; the owner also picks the system name vs. a custom name in the same wizard.

**Migration safety — the incident.** An earlier draft of this ADR deleted migration `000030`. golang-migrate's `file://` source requires a migration file for every version up to the DB's recorded version; a production DB at `version=30` with no `000030` file fails unrecoverably (`no migration found for version 30`) — an infinite boot loop, since the runner only auto-recovers `ErrDirty`, not a missing-version source. **Rule: never delete or renumber a migration any live database has applied — keep it forever, even superseded.**

**Consequences:**
- Existing production duplicates heal automatically via `000030` (unambiguous case) and can be reconciled by the owner for any case; no migration is ever removed. The owner-merge is idempotent.

---

## ADR-045: Migration robustness — fail-safe boot, append-only guards, schema-only policy

**Status:** Accepted; extends ADR-044

**Context:** Deleting an applied migration crash-looped production, from three compounding causes: golang-migrate's `Up()` hard-errors when the DB version exceeds the on-disk source's highest version (true both for a deleted migration and an ordinary image rollback); `restart: unless-stopped` turned the fatal boot into a ~1/sec loop; and the pre-migration backup ran unconditionally on every boot, so each loop iteration wrote a full dump.

**Decision — three layers.**
1. **Runtime (boot fails safe).** `database.MigrateWithBackup` reads the DB version and highest on-disk migration once: if the DB is ahead of the build, it logs a warning and starts anyway (migrations are additive, so an older binary runs fine on a newer schema); if up to date, it skips both backup and `Up()`; if pending, it backs up then migrates. A dirty database now fails fast with restore guidance instead of auto-retrying `Force(v-1)` forever. `fatalBoot` sleeps `BOOT_FAIL_BACKOFF` (default 45s) before exit so unrecoverable errors retry at ~1/min instead of ~1/sec.
2. **CI guards.** `tools/check-migration-immutability.sh` fails any PR that deletes or edits a migration already on the base branch. `internal/database/migrate_test.go` pins the expected core migration version to the actual max, lints for idempotent DDL (grandfathering pre-existing non-idempotent files), and checks gapless numbering and plugin up/down-pair coverage.
3. **Visibility.** `/admin/database` is one tabbed page: **Migrations** (core version, dirty flag, pending count, a DB-ahead/downgrade banner, the per-plugin grid, Apply Pending, history), **Health** (the same `RunStartupHealthChecks` the boot path runs, so boot and the admin tab can never disagree — `GET /admin/database/status` exposes it as JSON), **Backups** (the backup/restore plugins, Auto vs. Manual badges), and **Schema** (the D3 diagram, mounted lazily so it reads a real container width). `admin` defines `HealthChecker`/`BackupLister` interfaces and the app layer injects adapters, so `admin` imports neither plugin.

**Policy — migrations are append-only and schema-only.** Never delete, edit, or renumber a migration any live DB may have applied. New DDL must be idempotent (`IF [NOT] EXISTS`). One-time data corrections do not go in migrations — use an idempotent reconciler (an `EnsureX`/`MergeX` service method run from a boot backfill, an addon-enable hook, or an owner-triggered `SetupProvider`).

**Consequences:**
- Upgrades and rollbacks either work or fail with a clear message; the whole incident class (delete/edit/renumber/gap/non-idempotent/version-drift) is blocked at PR time.

---

## ADR-047: World-state broadcasts are audience-SPLIT, not audience-filtered

**Status:** Moot. The code it governed was deleted in #595; the calendar is
being rebuilt, #741.

It fixed calendar world-state events (weather, celestial) that were silently
dropped before reaching any WebSocket client, by splitting each broadcast
into a player-safe payload and a separate DM-only payload instead of
omitting GM-only detail from one shared payload.

Full text: https://github.com/keyxmakerx/Chronicle/blob/dfc73c78/.ai/decisions.md

---

## ADR-046: Calendar events get first-class RSVPs, distinct from session attendance

**Status:** Moot. The code it governed was deleted in #595; the calendar is
being rebuilt, #741.

It gave calendar events (festivals, downtime windows, one-off scenes) their
own RSVP storage and service, separate from session attendance, gated by the
calendar's existing visibility check and kept out of campaign/AI export.

Full text: https://github.com/keyxmakerx/Chronicle/blob/dfc73c78/.ai/decisions.md

---

## ADR-048: calendar-v4 — the Block is the calendar, and its honesty states are load-bearing

**Status:** Moot. The code it governed was deleted in #595; the calendar is
being rebuilt, #741.

It replaced the month-grid calendar with a four-zone "Block" component and
ruled a set of "honesty states" — cases where the UI must show absence or
uncertainty rather than guess at missing data.

Sections 17 and 18 (the availability overlay's role vocabulary and
per-member timezone display) are still live; that guidance now lives in
`internal/plugins/sessions/.ai.md` under "Role and Zone Display Rules".

Full text: https://github.com/keyxmakerx/Chronicle/blob/dfc73c78/.ai/decisions.md

---

## ADR-049: "no authenticated user" and "trusted system caller" are two states, not one empty string

**Status:** Accepted

**Context:** The calendar and timeline visibility filters treated an empty `userID` as meaning "trusted system caller" — but an anonymous HTTP request on a public campaign also carries `userID == ""` (`auth.GetUserID(c)` returns `""` with no session). So the most privileged branch of the filter was the one logged-out traffic took: `dm_only` calendars/timelines and per-user-restricted events were served to a visitor who never logged in.

**Decision:** The two states get two representations, and the trusted one is unforgeable from request data. `internal/permissions/viewer.go` defines `Viewer` with an unexported `system` bool and exactly two constructors: `RequestViewer(role, userID)` (anything from HTTP; an empty `userID` means anonymous and can never produce a system viewer) and `SystemViewer(role)` (a trusted in-process caller, stated at the call site). Every visibility filter asks `Viewer.SkipsPerUserRules()` (`system || CanSeeDmOnly(role)`) instead of testing the user id itself, so an anonymous viewer falls to the least-privileged path by construction. An empty user id is an absent per-user layer — never a sentinel, never substituted with a synthesized identity.

**Consequences:**
- The timeline's create-or-pick picker and the campaign timeline export adapter pass `SystemViewer` explicitly, with unchanged shipped behavior.
- `TimelineService` methods take a `permissions.Viewer` instead of `(role, userID)`; exported service methods build a `RequestViewer` at their boundary.

**Amendment:** `SkipsPerUserRules` correctly sends an anonymous viewer through the same per-user check as everyone else — but every deny-list predicate that check reaches (maps' `VisibilityRules.Allows` and its SQL twins in `ListMarkers`/`ListDrawings`, the WebSocket hub's `Message.AudienceAllows`, timeline's `canUserView`) matched a `DeniedUsers` entry by literal userID equality, and an anonymous request's userID is always `""` — never equal to a real denied id — so a deny list alone did not exclude anonymous. A player denied an item could log out and see it. The invariant: **whenever an item carries a non-empty deny list, an anonymous viewer is denied by it too**, since an anonymous session can't be proven not to be the specific player named. `permissions.DeniesAnonymous(deniedUsers, userID)` states this once; all four predicates call it before testing membership.

---

## ADR-050: An immutable plugin migration is repaired by a reconciler, and a half-applied one resumes instead of replaying

**Status:** Accepted; extends ADR-044/045 and ADR-028/030

**Context:** Two failures were invisible to CI because nothing in CI ever migrated a genuinely empty database. First, `foundry_vtt` migration 001 (`RENAME TABLE foundry_module_campaign_tokens TO foundry_vtt_campaign_tokens`) crashed on every fresh install because its source table's plugin had already been deleted — and `runSinglePluginMigrations` stops at the first failed migration, so no later, fresh-DB-safe migration for that plugin could ever run. Second, a plugin migration that failed partway through left earlier statements' effects in the database with no record anything had happened (MariaDB has no transactional DDL), so the next boot replayed from statement one and hit "duplicate column name" — an artifact of the retry, not the real cause.

**Decision:**
1. **An immutable migration that cannot run is repaired by a Go-side reconciler plus a new append-only migration — never by editing the old one.** `foundry_vtt.ReconcileConsolidationState` records 001 as applied wherever its RENAME has no source table; a new idempotent migration `002_ensure_campaign_tokens` states the post-consolidation shape. 001 is untouched, so the immutability guard stands, and a database that still has the predecessor table is left alone — 001 runs there for real.
2. **A plugin migration gets a pre-flight applicability check and partial-progress recording, not a transaction.** Every statement is validated against the schema catalogue, simulated forward, before any statement runs; if any statement can't possibly succeed, the migration aborts having executed nothing. If a statement fails anyway, the count that DID apply is recorded in a new runtime table `plugin_migration_progress`, keyed by a sha256 of the migration text and honoured only on a byte-identical match, so the next boot resumes after them instead of replaying.
3. **Every uncertain answer degrades to the pre-existing behaviour.** The pre-flight fails open when `information_schema` can't be read; an unmatched or missing progress row replays from zero.
4. **The guard is a fresh-DB replay, and a skip is a failure.** `make test-freshdb` replays the real bootstrap against genuinely empty schemas (both a from-zero and a pre-consolidation shape) as its own CI job, which greps for PASS on each named test so a silent skip fails the job.

**Consequences:**
- A plugin whose old migration is unrunnable now has a sanctioned repair that never touches the immutability guard, at the cost of stating the canonical schema in two places.
- Boot-time recovery semantics changed for all plugins: a failing migration may now abort earlier (pre-flight) or resume later (progress) — both strictly safer than replay, both falling back to replay when unsure.
- `plugin_migration_progress` is created by the runner itself, not by a migration, since it must exist before any plugin migration runs.

---

## ADR-051: The server records its own recent errors in a bounded in-memory ring, not a table

**Status:** Accepted

**Context:** Chronicle had no visibility into its own running process — no build/commit/uptime info and no trace of recent errors reachable by an admin. Errors went to `slog` → stdout → the container log driver, so "what broke overnight?" required shell access. The audit plugin can't serve this: it's DB-backed, keyed by campaign and user, and has neither key for an anonymous request or a `/healthz` 500.

**Decision:** A new leaf package `internal/observability` holds a fixed 256-slot, mutex-guarded ring of recent server errors, allocated at package init so it records from the first request. Read through the diagnostics catalog as `host.errors`/`host.errors-summary`.
1. **What's recorded** — 5xx responses and recovered panics only, decided by a named function (`ShouldRecord`), because eviction (not volume) is the risk: a 404 storm could evict the one 500 that matters. Each entry holds time, status, method, route template, a `Kind` (`KindApp` for a deliberate `apperror.AppError`, `KindRaw` for an error that escaped a handler), and the error string.
2. **What's deliberately not recorded** — no headers, bodies, query strings, user or campaign id. `PathFor` stores the route template, never the concrete path, since Chronicle routes carry live tokens (`/rsvp/:token`, `/join/:code`); the error string is capped at 300 bytes and passes through the existing secret redaction.
3. **In-memory, not persisted** — a table would need a migration, a retention policy, and would fail exactly when the database is the thing that's broken. A restart empties the ring, and each replica keeps its own; this cost is stated in the output, not hidden.
4. **Three distinct renders** — "provider not wired", "wired and holding zero", and "the ring wrapped, N evicted" must never look alike; an unwired provider explicitly denies meaning "no errors occurred."
5. **Two write hooks** — `app.errorHandler` records then delegates unchanged; `middleware.Recovery` records the panic value separately, since a recovered panic never reaches the error handler.

**Consequences:**
- An admin answers "what broke overnight?" from the admin UI with no shell access.
- Errors outside the two HTTP hooks (a service's `slog.Error`, a background goroutine) are still invisible here — a `slog.Handler` tee was considered and deliberately not built.
- The ring is not an audit trail and must never be cited as one.

---

## ADR-052: The per-day moon discs get their own container-query threshold, not the named-event one

**Status:** Moot. The code it governed was deleted in #595; the calendar is
being rebuilt, #741.

It gave the per-day moon-disc row its own, lower container-query width
threshold, separate from the named-event threshold, after a census showed
the discs were unreachable on phones and on any long in-world week.

Full text: https://github.com/keyxmakerx/Chronicle/blob/dfc73c78/.ai/decisions.md

---

## ADR-053: The Sync API toggle refuses the Bearer key, not the route — and enabling it is a decision only a human or a key-creation makes

**Status:** Accepted

**Context:** The `sync-api` addon toggle did nothing: `/api/v1` mounted `RequireAuthOrAPIKey` with no addon check, so a valid Bearer key worked regardless of the toggle, on both REST and the WebSocket (`AuthenticateKeyForWS`). Only `calendar`/`maps` sub-groups were gated via `RequireAddonAPI`.

**Decision:**
1. `RequireSyncAPIAddon` gates both `/api/v1` groups but short-circuits for the synthetic key a browser session resolves to — `sync-api` is an integration toggle ("no outside clients"), and Chronicle's own widgets authenticate on the same routes by session cookie; reusing `RequireAddonAPI` (which gates every caller) would break them.
2. It answers `403 sync_api_disabled`, not 404 — a 404 makes the Foundry module treat the Chronicle instance as too old, hiding the real cause.
3. It is not folded into `AuthenticateKey`, which stays answering "is this token a live key?"; each transport shapes its own refusal.
4. The WebSocket is enforced at connect only — dropping live sockets would make the toggle stronger than key revocation itself, which also only takes effect at reconnect.
5. `syncAPIService.CreateKey` re-enables the addon for the campaign after the key row commits, best-effort, so a campaign minting its first key isn't left with a dead token until the next restart.
6. A boot reconciler (`syncapi.ReconcileAddonEnablement`) enables `sync-api` only for campaigns that own a key and have no `campaign_addons` row at all — never overriding a row an owner explicitly set to off.
7. An unwired gate refuses: if `SetAddonGate` is ever not injected, `AuthenticateKeyForWS` fails closed with a distinct internal error rather than assuming permission.

`/api/version` and the Foundry module manifest/zip routes (their own per-campaign signed token) stay ungated by design.

**Consequences:**
- The toggle actually cuts off external Bearer-key access while leaving first-party browser callers and the operator's own key-management path unaffected.

---

## ADR-054: The sync API is a second door to the same rooms, and it checks the same locks

**Status:** Accepted

**Context:** Six features across three plugins (fog of war, map layers, marker/drawing/token delete, Player Notes, Notes) enforced a role on the web route but only a coarse permission tier on the `/api/v1` twin, because `RequireAuthOrAPIKey` synthesises permissions from a campaign role (Owner: read/write/sync, Scribe: read/write, Player: read) and every syncapi route checked only that permission — so a Player's own session could read fog of war the web UI refuses them.

**Decision:**
1. **The invariant:** for every resource reachable through `/api/v1`, the API route's authorization is at least as strict as the web route's for the same action.
2. **The mechanism:** routes declare a role floor, not only a permission. The role comes from the session's live membership role for the synthetic key, and is fixed to Owner for a real stored Bearer key (keys are strictly Owner-minted, and the WebSocket path already granted any valid key Owner role) — deliberately decoupled from the creator's current membership, so a key outlives its creator losing access, with `flagIfKeyOwnerLostAccess` surfacing that loudly instead of degrading quietly.
3. **The guard:** each syncapi handler resolves one role (`resolveRole`, pinned by `resolve_role_test.go`) and hands it to the same service-layer filtering the web path uses, so the two surfaces can't drift onto different predicates for the same resource.

A fourth permission tier (`PermGM`) was rejected: it would have required re-minting every existing integration key before map sync worked again.

**Consequences:**
- The web and API surfaces share one predicate per resource instead of two that can silently diverge.

---

## ADR-055: Visibility stays per-subsystem; the read-path rule is the one thing they share

**Status:** Accepted

**Context:** Chronicle carries five visibility models for five kinds of content: entities (`is_private` + `custom` mode with per-subject grants), markers/drawings/timeline (`visibility` enum + `visibility_rules`), tokens (`is_hidden`), notes (owner/`is_shared`/`shared_with`), and maps/sessions (none — shared by nature). The campaign `DefaultVisibility` setting is scoped to entities only, everywhere it's read. A sweep found no creation-path inconsistency but four read-path leaks: a session page naming linked entities without checking privacy, fog of war and GM layers listed to any player via the API, and timeline `EventCount` leaking the existence of per-user-hidden events.

**Decision:**
1. **The models stay separate.** A note is personal by nature, a marker on a shared map is public by nature, an entity is DM-curated — they differ because the content differs. Unifying them is a rewrite on the scale the calendar shows the cost of.
2. **The campaign default stays entity-only.** If a DM wants a hidden marker, they hide the marker — one click on an object, not a campaign-wide policy.
3. **The one rule every subsystem shares is on the read side: any query that returns content to a non-Owner filters by that subsystem's own visibility model, server-side, so hidden content is absent — not greyed, not counted, not named, not ordered around.**
4. **The four leaks are fixed under rule 3**, each with its own model: session entity names, the timeline count, and fog of war/GM layers over the sync API (ADR-054).

**Consequences:**
- A campaign-wide visibility default for everything, and a creator-only "Private" entity mode, were both rejected (see ADR-056 for the latter).

**Amendment:** Decision 4 said the timeline `EventCount` leak was fixed; it wasn't — the fold only reached the `dm_only` base-visibility predicate in the COUNT subqueries, never the per-user `visibility_rules` (`allowed_users`/`denied_users`) that resolve in Go (`canUserView`). A Player excluded from an event only by rules still saw a count one higher than the events they could open, an existence oracle. Closed by reusing rule 3's own read-path filter instead of duplicating it in SQL: `timelineService.ListTimelines`/`ListTimelinesForCalendar` recount each timeline's `EventCount` with the same per-event filter (`filterEventLinksByUser`) `ListTimelineEvents` applies to its rows, for any viewer that doesn't skip the per-user layer (`SkipsPerUserRules`); Owners/co-DMs and system callers keep the cheap SQL count since they see every event regardless.

---

## ADR-056: A toggle says what it does — code where the label is a promise, copy where the label is a name

**Status:** Accepted

**Context:** A sweep of every addon toggle found three defect shapes: Sync API overpromised (labelled a cutoff, cut off nothing — ADR-053); Sessions was misnamed (assumed dead, gated one dashboard block while its real routes sat under Calendar); and 7 of 14 addons showed "Campaign extension." as their whole description on the enable/disable screen because `PluginHubAddon` had no `Description` field, though the real text existed in `builtinAddons`.

**Decision:** The test: if an owner would flip a toggle believing it protects or cuts something off, the gate must be real — code; if the label merely points at the wrong thing, the label moves — copy. Applied: Sync API and Player Notes (five ungated routes) and the floating Notes toggle got code fixes (routes gated on the addon for every caller, since these are feature toggles, not integration ones); Sessions, the Co-DM "control the live world-state" clause, the Calendar card, and Media Gallery's "upload" wording got copy fixes; the Default Visibility "Private" option was removed rather than built, since creator-only visibility already exists per-entity via `custom` mode and a campaign-wide creator-only default would hide a DM's work from their own co-DM; all 8 generic addon descriptions now thread `Description` through `PluginHubAddon`; the drifted, dead `settingsFeaturesTab` (~900 lines) was deleted.

Also under this ADR: the partial-update contract test only recognised structs named `Update*Input`, so every `Update*Request` — including `tags.UpdateTagRequest`, where a rename could turn off DM-only — was invisible to it. The scanner now widens to `*Request`.

**Consequences:**
- Campaigns already storing `"private"` keep behaving as `is_private=true`; the constant stays for compatibility but the radio button doesn't.

---

## ADR-057: One visibility glance, shown to those who can change it, edited only in edit mode

**Status:** Accepted; amended to Option B — editing opens from the glance icon (click, Owner only) as the widget's existing right-edge slide-in card, rather than a hover popover. Hover stays the read-only key; the edit form's old inline mount is retired. Amended again (#1077): the page's glance stands at the top-right of the page, on the breadcrumb line, as a labelled control; the Owner clicks it and the editor unfolds from it as a popover. Clicking outside closes it only when nothing is unsaved.

**Context:** An operator asked for one visibility icon near the entity name that the DM team can glance at and click through to edit, replacing four separate implementations of the same three-glyph vocabulary (`fa-globe`/`fa-lock`/`fa-shield-halved`) — one of which (the "Details" card) showed even to Players, hard-coded a color no theme defines, and one of which (the "Permissions" row) was the editor bolted onto the read page. Two defects were found alongside: a Co-DM could not open a DM-only entity, because most `CheckEntityAccess` call sites passed raw `MemberRole` instead of `VisibilityRole()` (which promotes a DM grant to Owner); and a Scribe editing a DM-only entity was shown a wrong, default "Permissions · Everyone" because the widget swallowed a 403 on load and rendered its init defaults.

**Decision:**
1. **One component.** `visibilityGlance(state, viewer)` in the entities plugin replaces all four, keeping the same three glyphs, at the header position beside the name.
2. **Seen by the DM team, never by Players or visitors** — gated on `VisibilityRole() >= RoleScribe`. A badge visible to a Player would itself be evidence of hidden structure (ADR-055 rule 3).
3. **Colour from tokens** — `var(--color-accent)` for custom, `--color-fg-muted` otherwise; the hard-coded `#0d9488` is deleted from the tree and guarded by a render-contract test.
4. **Hover is a key, not a tooltip** — a portalled popover naming who has access (Everyone / DM team only / the actual custom grants), replacing native `title=`.
5. **Editing lives in edit mode only** — the auto-appended "Permissions" row and its heal goroutine are removed from the read page; the edit form's inline widget is the one editor.
6. **The two defects are fixed under this ADR, first**, needing no design: every `CheckEntityAccess` caller passes `VisibilityRole()`; the widget renders nothing on a failed load, never a default.
7. **`public` as a grant subject stays unfinished, on purpose, until wired as its own later slice** — migration `000028` added the enum value, but `ValidSubjectType` still refuses to write it. Half-wired is worse than absent.
8. **No "the party" audience** — a `role:1` grant ("every Player") is the working equivalent of a seeded Party group, which is not built.

**Consequences:**
- A single implementation and a single security predicate for entity visibility, instead of four independently-drifting ones.

---

## ADR-058: A picture inherits the permissions of the pages that use it

**Status:** Accepted; operator-ruled.

**Context:** A security audit found `checkMediaAccess` decided access from campaign membership alone, role-blind, never consulting the visibility of the entity a file hangs off (`media_files` carries no such reference) — so any campaign member could read any image, including DM-only artwork. Two facts shape the fix: a picture can be referenced by several entities (main image, cover, or inline in entry HTML), and Chronicle merges identical uploads by content hash, so a file can end up shared between pages nobody deliberately linked.

**Decision:**
1. **A picture is readable if at least one page using it is visible to the viewer** — not hidden if any page is hidden. The strict rule would break a public page with a dead image, which is itself a "something is being withheld" signal (ADR-055 rule 3), and is futile besides: the picture is already on screen wherever it's visible.
2. **This protects the picture, not the fact of reuse.** Putting a hidden page's artwork onto a visible page publishes that artwork; no access rule can undo it.
3. **Files no page references keep today's behaviour** — campaign membership at the existing threshold, since avatars, backdrops and freshly uploaded files have no owning entity by construction.
4. **The "where is this used" list becomes part of the permissions story** — `FindReferences` must be shown to an owner before publishing, not buried in one Owner-only fragment.
5. **Merging across different permission levels is refused, and the author is told** — a silent merge is how a secret map's artwork becomes reachable months later with nobody deciding anything.
6. **A signed URL is bound to the viewer** — today it's a bearer-token HMAC over `fileID:expires` valid an hour; binding identity in means a copied link is inert for anyone else. This doesn't replace decision 1 — a member can still mint their own link — it stops the link leaving.
7. **A public campaign stops serving every file unsigned** — unsigned anonymous access narrows to pictures used by pages an anonymous viewer may actually see (decision 1 with `RoleNone`), instead of every image in a public campaign.

**Consequences:**
- Access requires a lookup per image request, mitigated by caching the decision per (file, viewer); if the cache is unavailable the rule still applies, just slower.
- `FindReferences` must cover `cover_image_path` (not just `image_path`/`entry_html`) or the rule leaks through the missing column — this had to ship first, not later.
- Someone will lose access to an image they can see today; that's the point, and belongs in release notes, not a silent deploy.

---

## ADR-059: Chronicle stays separate from Grimoire; they integrate at the login and the link

**Status:** Accepted; operator-ruled. Open work: #634 (SSO/OIDC login, the first integration seam below).

**Context:** The operator asked whether Chronicle should merge into hunter-read/grimoire. Grimoire is a file-library manager (PDF indexing, battlemap images, tokens, audio, a flat markdown wiki for campaign tracking) with no entity, relation or timeline concept; Chronicle is a structured world (typed entities, a relations graph, a timeline, interactive maps, tag/group permissions, bidirectional Foundry sync). The stacks are disjoint (Python/FastAPI/SQLite/React vs. Go/Echo/MariaDB/HTMX) and grimoire has no plugin host to embed an application into.

**Decision:** Keep them separate, run both, and integrate at two seams:
1. **One login** — put both behind one OIDC identity provider (grimoire already speaks it; Chronicle doesn't), for one login and one user list.
2. **Cross-links, with a division of labour** — grimoire owns the library (PDF, battlemap image, audio track); Chronicle owns the world and links out to grimoire's resources via its published OpenAPI.

**Consequences:**
- Where both run, Chronicle's media scope may narrow to "pictures attached to entities," simplifying (not invalidating) `.ai/designs/2026-09-13-media-renovation.md`.
- Worth reimplementing from grimoire: OIDC, guest invite codes, a per-user revocable `.ics` session feed, a player-safe export, LegendKeeper import. Not worth reimplementing: PDF indexing, audio, 3D models, token/UVTT editors.

---

## ADR-060: A deleted world page is marked, not removed, until the Trash retention runs out

**Status:** Accepted; operator-approved design (page history, Trash, save clashes; #1006).

**Context:** Deleting a page ran `DELETE FROM entities`, which cascades into about twenty tables (relations, tags, permissions, map pins, calendar ties, session links, favourites, inventory). A Trash that copies the page out and re-inserts it on restore would have to know every one of those tables and keep up with each new one; missing one silently loses data on restore.

**Decision:**
1. Delete sets `entities.deleted_at`/`deleted_by` and stamps the page and its live sub-pages with one `trash_root_id`, so they restore together. Nothing that hangs off the page is touched.
2. Every read of `entities` excludes trashed rows. Inside the entities plugin `visibilityFilter` carries `liveOnly` for every role, owners included; reads that skip it add `liveOnly` (`FindByID`, `FindBySlug`, `ListByOwner`, sibling ordering). Other plugins add `deleted_at IS NULL` to their own joins (in the `ON` of a `LEFT JOIN`, so a row shows as if its page were gone).
3. Reads that must still see trashed pages say so: media "is this file used" checks (a picture on a trashed page must survive cleanup), the slug-uniqueness check, the sync-mapping list, and the armory ledger's historical names.
4. An hourly purge hard-deletes pages trashed longer than the site's `content.trash_retention_days` (30/60/90/180/365, default 30); the ordinary cascades then run.

**Consequences:**
- A new query against `entities` must exclude trashed rows, or a deleted page reappears in it. The Trash has no "delete forever" yet; the purge is the only hard delete.
- A trashed page still holds its slug, so a new page with the same name gets a suffixed slug.

---

## ADR-061: In the armory a DM grant acts as the Owner

**Status:** Accepted; operator ruling 2026-09-13 (#633).

**Context:** `VisibilityRole()` promotes a member the owner has given DM access to Owner, and is documented as a visibility rule. The armory's stash and shop handlers pass that promoted role into their services, so the grant also decides who may answer stash and purchase requests, open or close downtime and buy for any character. The operator ruled that such a member may buy on a player's behalf, not only see.

**Decision:** Armory handlers build their `Actor` from `VisibilityRole()`. Inside the armory, `Actor.IsOwner()` is true for the Owner and for members with DM access; Scribes stay below it. Other plugins keep `VisibilityRole()` for visibility only and use their own named checks (`CanControlWorldState`, `CanAuthorDmOnly`) for actions.

**Consequences:**
- Taking away a DM grant also takes away these armory actions on the next request.
- A new armory action that must be the Owner alone needs its own check on `MemberRole`; `IsOwner()` will not tell them apart.

---

## ADR-062: Game nights have their own switch

**Status:** Accepted; operator sign-off 2026-10-09 (#1119). Revises ADR-023's first bullet.

**Context:** ADR-023 put sessions under the calendar addon with no switch of its own, so a campaign that wanted a calendar got game nights, an RSVP card in every member's sidebar and the free-hours tools whether it played on a schedule or not. A separate "sessions" addon existed only to make the dashboard's sessions block available.

**Decision:**
1. The "sessions" addon is the Game nights switch. Its slug is kept so campaigns that had the dashboard block on keep game nights on. The sessions route groups require it and the calendar addon; the sidebar's Game nights app needs both (`navAppDef.needs`); the calendar shows nights, RSVP and free hours only with it on (`data-game-nights`).
2. New campaigns start with it off, like every addon without a `campaign_addons` row.
3. `sessions.ReconcileAddonEnablement` runs at boot and switches it on for campaigns that already have sessions, painted hours or proposals and no recorded choice. A recorded row, on or off, is left alone.
4. Nothing draws an RSVP panel automatically; the dashboard block is placed by the owner.

**Consequences:**
- A campaign whose owner had switched the old dashboard-only "sessions" addon off now has game nights off too, until the owner turns Game nights on.
- A new game-night route belongs in one of the two gated groups, or it answers while the switch is off.

## ADR-063: Feature scripts load on sight

**Status:** Accepted; operator sign-off 2026-10-10 (#1232).

**Context:** `base.templ` and the plugin body-script list put every feature's scripts on every page, about 3.6 MB (1.1 MB compressed) across 116 files, including signed-out pages and add-ons a campaign has switched off. Scripts can't move into page templates: boosted navigation swaps only `#main-content`, and `allowScriptTags=false` strips a swapped `<script>` (`tools/check-page-scripts.sh`).

**Decision:**
1. A plugin declares its widget scripts in `PluginRegistration.Widgets`: each entry is a `data-widget` name and its scripts in load order, the registering script last. Paths without a leading `/` are under the plugin's own `StaticFS` mount.
2. The layout emits the resulting map once, as inert JSON (`#chronicle-widget-scripts`) outside `#main-content`. It is the same for every page and campaign, so boosted navigation can't leave a stale copy.
3. When `boot.js` meets a mount whose widget isn't registered, it appends that widget's scripts to `<head>` (`async=false`, each URL once per page). `register()` then mounts it as before. Scripts created this way are not swapped content, so `allowScriptTags` stays off. `boot.js` loads only same-origin `/static/…*.js` paths from the list, whatever it contains.
4. Add-on gating needs nothing extra: a switched-off add-on's pages and blocks don't render its mount, so its scripts are never fetched.
5. `base.templ` keeps only the shell (htmx, Alpine, boot, theme, sidebar, search, notifications) and scripts that Alpine `x-data` needs before Alpine starts.

**Consequences:**
- The first time a feature appears after a boosted click, its scripts arrive after the page. They're cached immutably from then on.
- A script that starts itself on `DOMContentLoaded` or an htmx event instead of registering a widget can't load on sight. It becomes a widget when its plugin moves.
- Features move one plugin at a time (#1232), and the registry grows as they do. `tools/check-widget-mounts.sh` still requires every literal mount's script to be named in `base.templ` or `internal/app/routes.go`.

## ADR-064: Text a DM types into a page block is stored per page and block, in its own table

**Status:** Accepted (#1346, parent #1344).

**Context:** The Read-aloud, Table and Steps blocks hold text a DM types on one page. The two existing places for block data do not fit: a block's `config` lives in the entity type's layout, so every page of that type would share it, and a widget binding allows one binding per host and widget type, so a page could not hold two tables.

**Decision:**
1. The `pageblocks` plugin keeps one table, `page_block_content`, keyed by `(entity_id, block_id)`; `block_id` is the layout block's id. Several tables on a page, and the same layout on many pages, each get their own row.
2. The row holds one validated JSON document plus `kind` and `version`, as the quest sheet does, so a block's shape can grow without a schema change and concurrent edits get a 409.
3. The service filters on read: a DM-only table column is removed for any viewer below Owner visibility. A viewer below it may not save a table that has such a column, rather than have the save merged with columns they cannot see.

**Consequences:**
- Deleting a page deletes its block content (cascade); removing a block from a layout leaves its rows orphaned but harmless until the page goes.
- A new typed-in block kind adds a case to the plugin's validation, not a table.

## ADR-065: Tile sections sit beside rows, with sizes the widget declares

**Status:** Accepted. The layout editor that arranges tiles belongs to the Customize redesign.

**Context:** Rows of 12-unit columns suit prose pages, but a page of small widgets (a progress ring, a sky clock, a stat block) wants them at set sizes that pack side by side and grow when given room. The same need reaches entity pages, category dashboards, the campaign dashboard and game-system packages' own widgets (#1352, Chronicle-Draw-Steel#108), so one design has to serve all of them.

**Decision:**
1. A layout row gets an optional `kind`. Absent or empty is an ordinary row, so no stored layout changes and nothing is migrated; `"tiles"` is a tile section with no columns. A row is one or the other, and the save refuses a row that holds both. Tile sections sit beside rows, not in place of them; a page can mix both.
2. A tile is `{id, type, size:"WxH", config}`. `type` is a block-registry type and `config` is that block's own config, `visibility` included. Placement is order only (no x/y), so a neighbour changing size can never leave a stale position. One `tilegrid.Tile` type is stored by entity layouts and dashboards alike.
3. A block type declares the sizes it can take as `BlockMeta.TileSizes` (`tile_sizes`); empty means it cannot be a tile. A game-system or extension widget declares `tile_sizes` on its manifest widget entry, and the `ext_widget` block resolves sizes from the widget its config names (`BlockRegistry.TileSizesFor`), so a package supplies tile content without Chronicle knowing it.
4. Save rejects a tile whose type has no sizes, whose size is not in the type's list, or whose size is malformed (canonical `WxH`, 1 to 4 wide, 1 to 6 tall). Draw never fails: a stored size the type no longer allows falls back to the type's first size; a type that now allows none (or is gone) shows the "Block not available here" notice.
5. The grid is 4 columns, 2 below 640px (a tile wider than 2 clamps to 2), 12px gap, `grid-auto-flow: dense`, rows at least 104px. A tile grows to fit its content and never scrolls inside. Each cell carries `data-tile-w` / `data-tile-h`, which a widget reads at mount; `chronicle:tile-resize` announces later changes (`static/js/widgets/tile.js`).
6. Dashboards reach the registry through `campaigns.SetTileSizeResolver`, because the registry lives in the entities plugin, which imports campaigns.

**Consequences:**
- A widget that wants to be a tile must render sensibly at every size it lists, from the attributes alone.
- Withdrawing a size from a widget's list is safe for saved pages; removing every size turns its tiles into notices until the owner edits them.
- Extension widgets are resolved per campaign, so a widget the campaign has disabled shows the notice.

## ADR-066: Customize keeps one draft, applied by the plugins that own each part

**Status:** Accepted; operator sign-off on the Customize mockup, 2026-10-12 (#1361).

**Context:** Customize grew as separate tabs, each with its own Save, its own unsaved state and no way back from a mistake. The rebuilt Customize is one frame over many areas, and the owner needs to see and save everything they changed in one place. The parts belong to different plugins: the look to campaigns, categories to entities, later the menu and the library.

**Decision:**
1. Each owner has one draft per campaign (`customize_drafts`), a JSON object of named sections with a version. The page stores it as the owner edits; a write with a stale version is refused with the current draft, so two tabs or devices never overwrite each other silently.
2. A plugin owns its section: it registers how to apply it (`RegisterCustomizeSection`) and the page area that edits it writes only that key. Campaigns never imports the plugin; the apply runs through its service.
3. Save applies the sections in registration order through the same validation as each part's own API. A section that fails stays in the draft and the reply names it; the rest are saved.
4. Keys starting with `_` are the page's own (such as `_changes`, the save bar's list) and are never applied.
5. Undo, redo and the save bar live in the page; the server keeps only the latest draft.

**Consequences:**
- A part moves into the draft by registering a section and writing its key; until then it keeps its own Save, and its area says so.
- The draft is the owner's only. Co-DMs and AI editing are separate decisions.
- Save is not one transaction across plugins: a partial save is reported, never hidden.

## ADR-067: Diagram shapes are four new drawing types plus the arrow and the bubble

**Status:** Accepted; operator sign-off on the round-three mockup (#1354).

**Context:** The Shapes tool places rooms, areas, water, walls, arrows and speech bubbles on a map and lets them be selected, moved, resized and renamed. The AI map sketch (#1351) must later create the same records. Drawings already carry points, text, visibility and colours; there is no column for "what kind of box this is".

**Decision:**
1. A box kind is its own `drawing_type` (`room`, `area`, `water`, `wall`), not a `rectangle` plus a marker in another column. `drawing_type` is a VARCHAR(50) checked in Go, so this needs no migration, and the viewer, the server's validation and a sketch importer all read the kind from one field. Arrows and bubbles reuse `arrow` and `callout`.
2. A box is two corners stored top-left first (the server normalises), with a minimum extent of 0.5 percent per side. A wall has no text; the others have an optional name.
3. What a kind looks like belongs to the viewer and follows the theme, so the stored `stroke_color` and `fill_color` are valid hex but not used for these four kinds. A client that creates one sends type, points and name.
4. Selecting is done by the Move tool, with partial `PUT`s of only the changed field. Nothing about permissions changes: the draw gate, edit-own, delete-own and DM-only hiding apply to the new types through the shared drawing rules.

**Consequences:**
- A reader that does not know the four types (the Foundry module's overlay) skips them, as it skips the annotations.
- A kind that later needs its own colour or pattern adds a field to the contract and a rule here; until then a sketch cannot recolour a room.
- Old rectangles stay rectangles: they keep their own tool and are not selectable by this one.

## ADR-068: Adventures is a category only the DM team sees, closed in the one visibility predicate

**Status:** Accepted; operator sign-off on the trial-page mockup, 2026-10-12 (#1344, #1348); amended by ADR-070.

**Context:** A DM's prep (an adventure, its trials, the read-aloud text) must live beside the world it uses, with the same links, search and relations, yet never reach a player. Page visibility is per page, so relying on each page being set to DM-only would leak the first time one was not. The rule has to be a property of the category that every read path obeys without remembering to.

**Decision:**
1. A category is DM-team-only when its `preset_category` is `adventures`. No new column and no migration: the marker already round-trips through campaign export and import. "DM team" is a visibility role of Scribe or above, which includes a member with DM access (`VisibilityRole()` promotes them to Owner).
2. The rule sits in `visibilityFilter`, the one predicate every list, search, count, mention, relation, ancestor and backlink read shares (the calendar's mirror carries the same clause). No page-level setting can widen past it: a custom grant or tag grant on an Adventures page does nothing for a player. `CheckEntityAccess` applies it for the single-page gates (show, peek, preview, the editor's reads, the sync API, media), and fails closed when the category cannot be read.
3. A category-level read hides the category itself the same way: the sidebar, the category list APIs, the search page's category filter, the relations graph's filter, a member's own menu pins, the quest boards' homes, the category home (a 404, like a category never made) and its websocket events (`RequiresDM`).
4. The category cannot have kinds (sub-categories), and the marker is reserved: creating a category with it through the API or a package is refused. Only the idempotent `EnsureAdventures` sets it, from the seed lists for a new campaign and from the owner's Add Adventures button in Customize for an existing one. Existing campaigns are not changed by a migration, because the owner decides whether the category appears in their menu.
5. The default page layout is a data constant (`AdventureLayout`): the story and facts as ordinary rows, then a tile section of Read-aloud, Steps and Table (ADR-065).

**Consequences:**
- A new read path over entities must use `visibilityFilter` or the service gates; one that writes its own SQL against `entities` must add the clause. `internal/plugins/entities/adventures_integration_test.go` proves each existing path against a real schema.
- Moving a page out of Adventures, or deleting the category after moving its pages, makes those pages visible to players under their own visibility; that is the owner's explicit act.
- Players' stored favourites of a page that becomes hidden are filtered out on read rather than deleted.

## ADR-069: The page map is a page block that stores its own document, not a map on the maps plugin

**Status:** Accepted; design approved for #1347.

**Context:** A DM wants a small sketch of a trial, a room or a siege on the page itself, edited in place and written by the AI as text. The maps plugin already holds full maps (image, grid, drawings, pins, fog, per-viewer rules), and AI Import's map record makes one of those from the same kind of text (#1351). Using it for a sketch on a page would mean a second map per page, its own permissions and a navigation away from the page.

**Decision:**
1. The page map is the fourth `pageblocks` kind, `page_map`, in the existing `page_block_content` table: one JSON document per (page, block), a fixed 40 by 26 grid, at most 200 shapes and 200 markers. `kind` is VARCHAR(24), so there is no migration. The maps plugin is not involved, and a page map is not listed with campaign maps.
2. The line grammar lives in `internal/mapsketch`, shared with AI Import's map record, so there is one definition of the words `room`, `wall`, `pin` and so on. The page map adds `background`, `number`, `icon`, `page`, `dm` and `color`; the record's behaviour is unchanged.
3. DM-only is a marker flag, enforced by the same rule as a Table's DM-only column: a viewer below Owner visibility never receives the marker, and may not save a map that holds one. A marker's link to a page is dropped for a viewer who cannot open the page (the marker stays, as its note), and such a viewer cannot save the map either, because their copy lacks the link. No merge is attempted.
4. Amber is the Director's colour, so a custom colour in the UI standard's amber band is refused rather than left to look like a DM-only marker.
5. The map's text form goes through `PageMapText` and `SavePageMapText`, which apply the same permission rules as the HTTP save; a text that draws nothing does not replace a map. These are the AI's way in (#1555).

**Consequences:**
- A sketch on a page cannot be shown on a campaign map, and a campaign map cannot be pulled onto a page; converting is a future feature, not a property of this design.
- Every new field on a shape or marker needs the grammar, `Format`, the validator and the widget to change together; `mapsketch`'s round-trip test and the pageblocks validation tests are the guard.

---

## ADR-070: A Scribe sees what players see; hidden content is the owner's and Co-DMs'

**Status:** Accepted; operator sign-off on Sign-offs option A (#1716).

**Context:** A Scribe is a trusted player whose extra job is taking the party's notes. Until now Scribe was also the threshold for seeing hidden pages, secrets, GM-only fields, Adventures (ADR-016, ADR-068) and for opening the GM Screen, so the note taker read the DM's prep. A Co-DM (a Scribe with the DM grant) already exists for someone who should.

**Decision:**
1. "Sees hidden content" means the owner or a Co-DM: `CampaignContext.CanAuthorDmOnly()`, or a visibility role of Owner where a role is passed (`VisibilityRole()` promotes the DM grant). That replaces the Scribe threshold in `visibilityFilter` and its calendar mirror, `CheckEntityAccess`, the Adventures rule, secret and GM-only field stripping, the GM Screen, NPC Reveal and the sync API.
2. A Scribe keeps write access, limited to what they are served. Every Scribe write route on a page checks that they can see it (404) and edit it (403). Text whose stored copy holds secrets is read-only to them, because their copy left the secrets out and a save would erase them. A fields save keeps the stored hidden values. Their new pages are always open to players, and they cannot put pages into Adventures, hide or show pages in bulk, or make a post GM-only.
3. Explicit audiences stay: a journal note shared with "DM and Scribes" still reaches Scribes, because its author chose that audience. The Members page role guide is unchanged.
4. Owners are told once which of their Scribes this changes, by a bell note from a one-time boot reconciler (`noteScribeAccessOnce`), so an owner who wants a Scribe to keep access can make them a Co-DM.

**Consequences:**
- A new read path decides "can see hidden" with `CanAuthorDmOnly()` or an Owner visibility role, never `MemberRole >= RoleScribe`; that comparison now means "may write".
- A new Scribe write route on a page needs `requirePageWrite`, and a new write of text or fields must keep what the Scribe was not served (`hidden_parts.go`).

## ADR-071: The AI engine is a small core; each feature brings its own AI part

**Status:** Accepted; operator sign-off on Sign-offs option B (#2012).

**Context:** `ai_workspace` grew to about 32k lines, over half of it knowledge of other features (`records/`, plus `internal/app/ai_*.go` adapters). Every feature that an AI could read or change had to be written into the AI plugin, so it grew with each feature and imported plugins it should not know.

**Decision:**
1. `internal/aiplug` is the contract: `Kind` (a block an AI can ask to write), `Lookup` (a `what:` it can ask, which is also a tool on a connected AI app), `Record`, `Actor`, `Plan` and the shared field helpers. It imports no plugin.
2. A feature's AI part lives in the feature's own plugin and implements `aiplug`. `internal/app` registers it (`addAIKinds`, `Lookups.Plugged`); the engine never imports the feature for it.
3. The engine (`ai_workspace`) keeps what is AI itself: keys and the MCP endpoint, export, parsing, review, applying, privacy and size caps, and rendering a record's body (`aiplug.Text`).
4. Features move one at a time; game nights first, then the calendar. A moved feature's kind, lookup and tool leave `records/` and `connector/tools.go`.

**Consequences:**
- A new feature's AI support is a file in that feature's plugin, never an edit to `ai_workspace`.
- A plugged lookup is answered after the built-in ones and listed before `format`; a built-in `what:` always wins.
- A kind's body reaches storage only through `Record.BodyEntry`, so links and GM-only markers stay the engine's job.


## ADR-072: A page has one WebGL2 context and one slow-device verdict

**Status:** Accepted; follows the operator's question whether the painted crafting benches double up on the sky's engine (#2053).

**Context:** The painted sky (`sky_gl.js`) held the page's only WebGL2 context and its own session verdict that a device paints too slowly. The painted crafting benches need a graphics-card pass too. A second context per feature runs into the browser's small context limit, gives two things to restore when a context is lost, and lets one feature run its richest look on a device another has already found too slow.

**Decision:**
1. `static/js/widgets/gl_shared.js` (`SharedGL`) owns the page's one WebGL2 context on one hidden canvas, the shader compile and uniform helpers, and the slow-device verdict (`isSlow`, `markSlow`, `onSlow`, kept for the session under `chronicle.sky.basic`). It is loaded globally before the sky.
2. Each user draws into the shared canvas's lower-left corner and copies its picture out at once; the canvas only grows. A lost context is restored once, and each user rebuilds its programs when `gen` changes.
3. Whichever user measures the device as too slow for its graphics-card look marks the verdict; every user then draws its plainer look for the rest of the session. A user's own test switches (the Design Lab's pretend-slow) never mark it.
4. Scene art stays with each feature: the sky's shaders in `sky_shaders.js`, a bench's scene in its own `craft_paint_*.js`. Only the context, the helpers and the verdict are shared.

**Consequences:**
- A new WebGL feature uses `SharedGL.context()`, never `getContext('webgl2')`, and reads `SharedGL.isSlow()` before choosing its richest look.
- A page that loads `sky_gl.js` must load `gl_shared.js` before it, including the Foundry module's vendored copy of the sky.

## ADR-073: Restore runs inside Chronicle, behind a maintenance gate

**Status:** Accepted; refines ADR-036 (its "the UI does not auto-snapshot" consequence no longer holds) (#2085).

**Context:** The admin Restore button ran `scripts/restore.sh` from inside the running server, and the script refuses to run while `/healthz` answers, so it could never restore anything.

**Decision:**
1. `internal/maintenance` holds one shared `State` and the global gate middleware (after CORS, before CSRF). While a restore runs, every request except health probes, `GET /static/…` and the restoring admin's own pages gets a 503 with `Retry-After` (a plain page for browsers, JSON for API, Foundry and websocket callers). The restoring admin is recognised by the SHA-256 of their session token, stored in a marker file, never by a guessable cookie.
2. The marker (`<BACKUP_DIR>/.chronicle-maintenance`) is written before the gate closes and removed on success or when an admin leaves. A restart with a marker present comes back closed and says the restore was interrupted.
3. `restore.sh --from-inside` lifts the "server is running" refusal only when the marker is `running` for this manifest, the run token Chronicle put in the script's environment matches the marker, and `/healthz` answers `maintenance`. By hand against a live site the script still refuses.
4. The script saves the current database as `chronicle_pre_restore_manifest_<TS>.txt` before dropping it, and stops if it cannot (`--no-safety-backup` for a database too broken to dump).
5. After a successful script run Chronicle resets its DB pool, runs the same migrations as a boot, deletes derived Redis caches, forces every session to re-check its user, then opens. On failure it stays closed and shows the output, the safety copy and a by-hand command, with a "Leave maintenance anyway" button.

**Consequences:**
- Background schedulers are not paused (no shared mechanism exists); only HTTP traffic is gated.
- The restore page needs no layout while closed, because the layout reads the database.
- The change log row for `restore.started` lives in the replaced database; the server log keeps it.

## ADR-074: The guest preview is a middleware downgrade, not per-handler display logic

**Status:** Accepted. Extends the player preview (a display cookie) without changing it.

**Context:** The owner could not find how to look at the dashboard a guest sees. Seeing the campaign as a guest must show exactly what a visitor who is not a member gets. The player preview does this with display logic: about 25 handlers each ask `ViewingAsPlayer` and cut their own output. Copying that for guests would put a second copy of the visitor rules in every handler, and each missed handler would show the owner something a guest never sees, a preview that lies.

**Decision:**
1. `AllowPublicCampaignAccess` builds the visitor's `CampaignContext` once (`GuestPreviewContext`) for a real owner or co-Director on a GET or HEAD of a public campaign with the guest cookie. Every handler downstream runs the code path a visitor runs. The context is built from nothing but the campaign, so a field added later defaults to no access.
2. The downgrade only lowers privileges, is honoured only for the DM team's own requests (a player or non-member sending the cookie gets nothing), and never touches a write, so leaving the preview and anything the owner does always works. A private campaign is never downgraded: guests cannot open it, so asking for its guests' dashboard sets no cookie and lands on Home with a note saying so (`?dashboard=guests`, display only).
3. `Preview`, `PreviewerRole` and `PreviewerCanDM` exist only to draw the preview's chrome (the "Dashboard for" line, the strip, the eye, the way back). Nothing may grant access from them.
4. `RequireCampaignAccess` refuses a GET or HEAD of a members-only route during the preview as it would a non-member: a page gets a small page with a way back, a fragment gets the 403.
5. The layout injector builds the shell from the downgraded context and clears the site-admin flag, so the sidebar, top bar and blocks are the visitor's.
6. The REST API's session door (`syncapi.RequireAuthOrAPIKey`) resolves the member itself, so it asks the same rule (`campaigns.GuestPreviewLowers`): a lowered read gets no session identity and ends where a visitor's does, at the Bearer path's 401. A real API key is untouched.

**Consequences:**
- The signed-in session stays, so a per-user grant made to the owner's own account on a page still matches where a signed-out visitor's would not.
- The player preview stays a display cookie; moving it to the same downgrade is a separate change.
- `tools/player-crawl` walks "owner previewing as a guest" and must see no page a stranger cannot open.

## ADR-075: Hero-choice rules are rows with a fixed precedence, and a waiting pick is never a field

**Status:** Accepted; operator picked marks on the entry list with Open, Ask first and Not here (#2392).

**Context:** Directors want to limit what players pick for ancestry, class, kit and the other pick-list steps, require a pick, or make a player ask first, for everyone or one player, for the game's entries and the campaign's homebrew alike. Heroes store an entry's name, and Foundry and the sheet read the field as real.

**Decision:**
1. One row per (campaign, system, field, source, entry key, target) in `campaign_choice_rules`, state `open` (per-player exception only), `ask_first`, `not_offered` or `required`. Target `''` is everyone. The key is a package entry's slug or a campaign entry's id, or `*` for all of one source. No row means open.
2. The most specific rule wins, never write order: the player's entry row, the player's group row, the row for everyone about the entry, the row for everyone about the group, open. An entry the viewer wrote (a grant) or that is kept to a character they play counts as open for them between the first two. If any entry resolves to required, the list is those entries plus the viewer's open-pinned ones, and a list of one is filled in.
3. The filter sits at `CharacterChoiceList`, after sources merge, so every reader agrees. Directors are never limited; Scribes making a hero for the table are not; a hero already made is never changed, only flagged on read.
4. A step a rule applies to takes only names from the list on every player write path, with one plain refusal whether or not an unreadable entry has the name.
5. A pick that needs a Director's yes is a row in `campaign_choice_requests`, never in `fields_data`.

**Consequences:**
- Heroes store names, so renaming a campaign entry leaves a hero flagged as holding an unknown name until names carry the key (follow-up).
- A new rule table or state needs the evaluator in `choice_rules_eval.go` changed first, and its tests, not a second copy of the precedence.

## ADR-076: The guest preview can show a visitor who came in on a guest code

**Status:** Accepted; operator picked "both, with a switch" (#2560). Extends ADR-074.

**Context:** Someone who joins on a guest code reads the campaign on a look-around pass, on a private campaign too, and only they get the hero try-out. The guest preview showed a visitor with no code, so a Director could not see what the people they send codes to see, and on a private campaign could not preview guests at all.

**Decision:**
1. A second guest preview, cookie `chronicle_view_as_guestcode`, lowers the DM team's own reads to `GuestCodePreviewContext`: the same context as `GuestPreviewContext` plus a pass (`VisitUntil`) ending a week from now. A pass gives exactly what a public visit gives (`RoleNone`), so this lowers as far as ADR-074's preview does.
2. Unlike ADR-074 point 2, this preview works on a private campaign, because a pass opens one for reading. The no-code preview still needs a public campaign.
3. Every other ADR-074 rule holds: only for the DM team's own GET or HEAD, never a write, chrome fields grant nothing, members-only routes are refused, and the REST session door lowers the read (`guestPreviewMode` is the one rule all of them ask).
4. The strip under the top bar switches between the two visitors on a public campaign; a private campaign's Home note offers the guest-code view.

**Consequences:**
- The preview's pass date is made up (a week out), so the visitor banner shows a date a real pass holder would see their own version of.
- `tools/player-crawl` still walks the no-code preview only.

## ADR-077: Decks are their own plugin, the server draws, a card has copies, the pile has no order

**Status:** Accepted; operator signed the design (#2561, #2566).

**Context:** Card decks look like a rolling table with a fancier face, so extending the rolling tables was the obvious start. A rolling table is saved as a whole set with the last write winning, is rolled in the browser, and is readable by Scribes. A deck needs the opposite on every count: two people move cards at once, a hidden card must never reach a player's browser, and a Scribe is a player here.

**Decision:**
1. Decks are a plugin of their own (`internal/plugins/decks`), behind the Card decks add-on, with their own tables, not an extension of rolling tables.
2. The server draws. A draw picks uniformly at random among the pile's copies at that moment with crypto randomness, inside one transaction that holds the deck's row lock, so no browser ever holds the pile.
3. A card has copies, not weights: a card at three copies is three rows in `deck_copies`, and a copy is in exactly one zone. A weighted pick cannot be a physical deck with a used pile.
4. The pile has no stored order, so there is no order to leak, reorder or replay. Shuffling the used pile back is a zone change. A shuffle is never stored and every draw is random at that moment, except that a Director may name one card to come up next and one to come up last; those two fields are Director-only, are on no player type, and change nothing a player reads.
5. Every move claims its copy with a conditional update on its zone, holder, face and open mark, and checks the rows it changed. A player and a Director get separate response types with no hidden field on the player ones; a thing a player may not see answers 404.

**Consequences:**
- A new field on a card is hidden from players until it is added to a player type on purpose; there is no blanking step to forget.
- Anything that needs the pile's contents to leave the server (a "peek", a client-side shuffle) is a new decision, not a setting.
- A copy returning to the pile gets a fresh id, so a remembered id cannot be tracked through the pile.
- Turning a card over and showing it are separate marks (`face_up`, `is_open`). One mark would make a player's private turn the same event as a show, so every other player would be told that a card was turned, and which hero turned it; with two, a turned card and an unturned one are the same bytes to everyone but the holder and the Directors.
- A change to the zones or the claim rule changes the move table in `internal/plugins/decks/.ai.md` and its tests first.
- Who is told of a move, live and on the bell, is a function of the move and the deck's settings alone (`audience.go`), never of which card a copy is, and a live message carries no payload. A player's socket therefore receives the same messages, in the same order, whatever a Director does out of sight; a Director's private acts tell Directors only. A new action or setting changes that function and its table test first.

## ADR-078: A card's picture is decided by the card's visibility, and the guard overrides a signature but narrows nothing a page shows

**Status:** Accepted; the card picture step of decks (#2567).

**Context:** A face-down card's face is never sent to a player until they turn it over, and its picture is part of the face. The picture is a campaign media file, and the media server has its own rules: ADR-058 decision 3 serves a file that no page references to any campaign member who has its id, and `/media/list` lists the campaign's pictures to Scribes. A card is referenced by a deck, not a page, so without a rule of its own a Scribe could browse the art of a hidden deck, and a member who once saw a card face up could fetch its picture again while it lies face down.

**Decision:**
1. A card's picture is a campaign media file id, never a URL or path. The decks plugin checks it on save through an interface it declares (`Pictures`), implemented in `internal/app` over the media service: an image of this campaign, not a note picture or page file, not in the campaign Trash. Every refusal reads the same.
2. The media plugin declares `CardPictureGuard`, set and wired like `MapImageGuard` on the media server and the sync media API. The media server refuses the original and every thumbnail of a card's picture, with the usual 404, to anyone below Director unless a copy of a card wearing it is face up to them now. The decks plugin answers by building what the viewer would be sent and looking for the card in it, so the picture is open exactly when the face is.
3. The guard runs even for a validly signed link, like the map guard: a signature proves the link is genuine, not that its holder may see a face-down card. The cookieless links the media server and the notes app mint for the owner's tools stay Director-equivalent, so no path that signs one may sign a card's picture for a member the card rule refuses; `SignedLinksForMember` applies the rule.
4. The guard only replaces the "no page references it, so any member may fetch it" grant. A file that is also on a page the viewer can see stays visible through the page rule; the guard narrows nothing a page already shows.
5. Listings below Director leave every card picture out in the query (`NOT IN`), so totals stay right: the picker and the sync media API alike. Listings are stricter than the fetch on purpose: the page exception would cost a full reference scan per picture, and a listing is not how a page shows a picture. "Where is this used" names a card to Directors only.
6. Any error in a card-picture check refuses and logs. Nothing about a card-picture decision is cached.
7. An upload of the bytes of a card's picture is not merged into it for anyone below Director, when no page references the file; it is stored as a separate file by the same branch as ADR-058 decision 5's refused merge, with the same lookups so timing matches. Otherwise decision 3 would merge it and tell the uploader the image is in a deck they cannot see. A failing check takes the same branch. Decision 5 itself is unchanged.

**What the guard does not claim:** a viewer who has been shown a face has seen its picture and may keep a copy. Cookieless API-key links live 15 minutes and are not tied to a viewer. The guard exists so that a picture nobody has been shown cannot be fetched or listed.

**Consequences:**
- Every campaign file request costs one extra lookup of `deck_cards` on `(campaign_id, picture)`, whoever asks; the viewer's role and the card's visibility are looked up only for a file that is a card's picture. A campaign without decks tables answers "no card pictures" rather than failing.
- A trashed picture opens until its purge, as it does for a page, so a card keeps showing it until then; after a purge the card keeps a dangling id and renders without a picture.
- A new way to read a face (a new zone, a new setting) changes `playerDeck` and so changes the picture rule with it; there is no second copy of the rules to update.
- A new place that mints cookieless media links for members must ask the card rule first.
- Two readers were added under the same rule. A hand card a Director turns over for everyone is face up to every member, so its picture opens to every member until it is taken back. Cards offered to an asked player are face up to that player alone while the ask is open.
- A peek (off by default, per deck, never while the campaign plays in one room) shows a holder a face without turning the card. Its picture opens to that holder once they have looked, not before, and closes when the copy moves or peeking is switched off. A player's Show reaches every member only where the deck's `showAll` is on.


## ADR-079: A card's tests are the Director's by default, judged on facts read as a Director, and a moment never deals

**Status:** Accepted; the server half of card conditions in decks (#2569).

**Context:** A Director wants a card to come up when its moment comes: a hero's stamina falls, a tag goes on, a layer is applied, a tracker rises, or the Director says so. The facts live in four other plugins. The draw is also the place where a hidden condition is most likely to leak: a player who is refused a draw, or who is told a deck is empty, must not be able to learn which hidden test is why.

**Decision:**
1. A card has up to four tests that must all hold: `number`, `tracker`, `tag`, `layer` or `say`. Each is printed on the card (a player reads it with the face) or the Director's own (never sent to a player). They are one JSON list in `deck_cards.when_json`; `when_open`, `has_when` and `fits_since` are derived. No formulas, no "any of".
2. One function checks a list of tests (`ValidateWhen`); one writer says a test in words, for the editor, the notice and the card face. A typo in a request is refused by name at decode, never stored as a test that does nothing.
3. The facts come through an interface decks declares (`Facts`) and `internal/app` implements over the entities, tags, trackers and transformations services. Every read is as a Director would see it. A fact that cannot be read is a missing fact and a test on it does not hold, so a failing or degraded source can never make a card come up. Numbers are the stored sheet with the page's layers applied (`set` and `add` in order); what only the browser works out is not judged.
4. A Director's draw and "draw another" pick among cards that fit; nothing fitting is a 409 and reshuffles nothing (a reshuffle is for a truly empty pile). Deal by name ignores conditions. A player's own draw only pulls cards with no test or with printed tests that all hold; a card with a Director-only test is never in the set, whether or not it holds, and its facts are not read. The player's reply when nothing is eligible is the empty-pile reply, byte for byte.
5. A moment is a waiting notice for one deck, with at most one open per deck (a unique key on `open_deck_id`, NULL once closed). It is raised on the rising edge of "some card fits" (`fits_since`), picked blind and weighted by copies, re-picked while another card fits, and lapses when none does. Chronicle never deals on its own: the Director answers (deal, draw another, let them draw, not now). An answer that deals is claimed inside the draw's transaction, so two Directors cannot both answer. "Let them draw" invites the hero's claimed player; the invited draw picks among cards that fit, spends no draw and closes the moment.
6. Rechecks are woken, not polled. A watcher coalesces pokes per campaign from the entity events, the tag hooks, the layers notifier, a new always-on trackers observer and decks' own writes; the recheck begins with one indexed question so a campaign that watches nothing costs one lookup after a page save. A Director's read looks again at most every 5 seconds per campaign, which covers a change no hook saw.
7. That a moment came, which card, whether a hidden test holds and what was read are Directors-only by every channel: the websocket message `decks.moment` is `RequiresDM` with no payload, and the moment routes answer 404 to anyone else. Only the invited player learns of an invitation (a bell entry on the existing card-decks choice and a payload-free `decks.changed`).

**Consequences:**
- A new kind of test is a new key set in `keysOf`, a branch in `check`, `sentence` and the judge, and a row in the two-worlds leak test.
- A new source of change for a fact is a new `Poke`; until it exists the Director's own read is the backstop. Known gaps: a tag deleted outright, a page cloned with its tags, a page deleted through a path that publishes no event.
- The trackers plugin gains an observer interface beside its owned-kind listener; the listener is unchanged.
- A printed test is the player's to read, but whether it holds is not: what a player is sent about a deck does not depend on it.

## ADR-080: A campaign's card borders are kept where the card's own truth is, and applied in the pick list

**Status:** Accepted; operator decision on an owner choosing a card's border (#2650).

**Context:** A hero creator card can wear a border from the `cardborders` library. A campaign's owner wants to choose the border of any card, a game system's own entry as much as the campaign's homebrew. A package entry is a file the campaign cannot write to, and its property map is shared and cached across campaigns. A campaign's own entry already holds `card_border` / `card_colour` and is checked by `validateCardLook` on every write.

**Decision:**
1. A package entry's choice (including a derived entry, key `parent--child`) is a row in `campaign_card_looks`, keyed `(campaign, system, field, entry key)`. No row means the game system's own look; a row with an empty border means no border.
2. A campaign's own entry has no row: the choice is written into that entry's own `card_border` / `card_colour` as a Director's change (`SetCardLook`), so the entry stays the one truth and nothing shadows it. Only an accepted entry can be changed this way; a draft or sent entry is its writer's until a Director accepts it.
3. The row is laid over the package entry inside `CharacterChoiceList` (after the overlay, before the limiter, and on the derived-entry path), on a copy of the property map, so the creator, the try-out, Foundry sync and the AI lookup all read the owner's choice with no adapter of their own. The package's own look is kept on the choice (`SystemLook`) and `LookChanged` is set; only a Director's plan carries them.
4. A failing look read is logged and the package looks are served: a look is not a rule, and the pick list must stay up.
5. The Customizer section `herolooks` checks every item against the campaign's real list before writing anything, and stores nothing for a choice equal to the game system's own look.

**Consequences:**
- Deleting a campaign entry also deletes the rows of the entries derived from its slug.
- A player's own entry shows the border its writer chose until a Director accepts it; after that the owner's change to it is an ordinary edit of the entry.
- An AI `system-entry` write of `card_border` to a campaign entry is that entry's truth; it is not shadowed by a row.

## ADR-081: One effects engine with four ways to draw, chosen per effect

**Status:** Accepted; operator decision on the Sign-offs card "How far should the new effects engine go?" (#3064).

**Context:** Cut scene layers, crit effects, token frames, item looks, the shop and the sky were each drawn by their own code, most of it soft dots on a low-resolution 2D canvas. Only the dice had bloom and a tone curve, nothing shared light or timing, and the operator found the results short of modern detail. Studios split the work the same way everywhere: what flows (fire, smoke, water) is simulated offline and played back, and what must stay sharp or respond is drawn live.

**Decision:**
1. One engine, `static/js/fx/`, on WebGL2, draws every new effect. WebGPU is not on every device Chronicle runs on, and transparent video needs two encodings to cover browsers, so plates are images.
2. An effect picks, per piece, one of four ways to draw: a finish over a picture other code drew, a baked plate, a live recipe, or the shared fluid. No one way is the ceiling; the operator asked for all four to stay available.
3. Everything is drawn in linear light into float targets and passes once through one finish (bloom with no brightness cut-off, a film curve, grain). A recipe never tone-maps on its own.
4. An effect's timing is data: a score of notes on a clock a note can hold. What plays when is data too: rules that match what happened (`when`, `if`) to a score, first fit wins. A player's choice for an ability, a character's style and a campaign's defaults are all lists of such rules.
5. Every effect names a stand-in, and the engine is asked (`FX.can`, `FX.mode`) before anything is built, so Off, Calm, a device without WebGL2 and a slow device each get something honest.
6. The asset maker (`tools/forge/`) is how an effect is recorded and measured before it is shown. Flashes are counted against the three-a-second limit there, not judged by eye.

**Alternatives Considered:**
- A finish over the existing drawings only: about a week of work, but it adds no detail that was never drawn.
- An existing engine (PixiJS, three.js post-processing, a particle library): each covers one of the four ways, adds a large script to pages, and would not run unchanged inside Foundry beside its own PixiJS.
- Pre-made effect clips, as the best-known Foundry effects use: the licences of the well-known packs do not allow shipping them, and video with transparency is not portable.

**Consequences:**
- Existing effects keep working as they are and move over one at a time; the finish alone can be laid over any of them first.
- Each `FX` makes its own graphics context. A page with many small effects has to share one, as the sky and the crafting bench do, before items and shops move over.
- A plate is a download (about 330 KB for the fire) and its motion is fixed; a live recipe is a few KB but costs the device more.
- The Foundry module will need its own copy of the engine, kept identical by a guard as the cut scene engine is.
- Speed on real devices is unmeasured: everything so far was drawn in software.

## ADR-082: A save point copies a campaign's rows table by table, read from the schema, outside the plugins' own services

**Status:** Accepted; operator decision on whole-campaign save points and going back (#3052).

**Context:** The Director wants named save points that hold the whole campaign (pages, sheets, maps, calendar, shops and every later feature) and a way to put it all back. Asking every plugin to export and import its own rows would leave out any plugin that forgot, and a half-restored campaign is worse than none. Plugins otherwise reach each other only through service interfaces (T-B2).

**Decision:**
1. The history plugin reads which tables belong to a campaign from information_schema each time: every table with `campaign_id`, then tables reached from those by foreign key. Only the exceptions are listed by hand (`notSaved`, `keptAsIs`, `keptColumns`, `keptSettings` in `internal/plugins/history/plan.go`). It reads and writes those tables directly, the one sanctioned exception to T-B2, because the copy must be one consistent read and the restore one transaction.
2. A new table with `campaign_id` that is neither saved nor listed fails `TestFreshDatabase_EveryPluginSchemaApplies`.
3. Going back never changes access: members, invites, keys, co-DMs, removed members, per-thing permissions and every row's visibility stay as they are now. People's own notes and pictures stay as they are.
4. Rows outside the copy that point at rows going back removed are settled by their foreign key's own delete rule (CASCADE deletes, SET NULL clears), one level deep, in the same transaction.
5. The campaign is closed while it goes back by an in-process gate; the pause is per process, so a deploy running two instances at once has no gate on the other.

**Consequences:**
- A new plugin's tables are saved with no work; a plugin whose table holds access or a personal choice adds it to `notSaved`.
- Pictures (files on disk) and rows of excluded tables pointing at things going back brought back are not reconciled.

## ADR-083: The sky has its own graphics context and shows its canvas

**Status:** Accepted; refines ADR-072, whose one slow-device verdict stands.

**Context:** ADR-072 gave every painter one hidden canvas and had each copy its picture out. The sky repaints all the time a calendar is open, and copying a WebGL canvas into a 2D one each frame is a read back from the graphics card in some browsers, Firefox among them. The realistic sky was also one large program, which some drivers take many seconds to build while the page is held.

**Decision:**
1. The sky opens a second context with `SharedGL.open()`, under the same rules as the shared one, and puts that canvas in the page behind the pane's own. Every other painter keeps using `SharedGL.context()`.
2. Only one sky at a time shows the canvas; the others on the page are painted beside it and copied. A pane takes it from the header's sky and gives it back.
3. The sky is a list of layers (`SkyReal.layers`), each drawn by a small program over the part of the pane it covers. The programs and pictures a moment needs are asked for when it needs them, and the basic sky shows until they are in.
4. A device is judged by the graphics card's own time, read from a fence.

**Consequences:**
- A page with a sky and a painted bench holds two contexts, still far from the browsers' limit.
- What a sky is made of can be tested without WebGL.
- A new kind of weather is a layer or a picture, not more code in one program.
