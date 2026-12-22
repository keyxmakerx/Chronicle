# Data Model

The migrations are the source of truth: `db/migrations/*.up.sql` (core, runs
first) and each plugin's `internal/plugins/<name>/migrations/*.up.sql` (runs
after core, in rank order, `cmd/server/plugin_schemas.go`). This file is a
derived summary; update the affected part with each migration. A plugin with
no `migrations/` directory reuses core tables (ADR-028).

## Conventions

**Naming.** Tables and columns are `snake_case`, table names are plural.
Primary keys are `id`: `CHAR(36)`/`VARCHAR(36)` UUID (generated in Go) for
anything a user creates, `INT`/`BIGINT AUTO_INCREMENT` for join tables and
logs. A campaign-scoped table carries `campaign_id`. Most tables have
`created_at`/`updated_at` DATETIME columns, usually `DEFAULT CURRENT_TIMESTAMP`
/ `ON UPDATE CURRENT_TIMESTAMP`.

**Ownership.** `created_by` records the acting user on most tables and has no
FK-cascade behavior that deletes content when the user is deleted.
`entities.shop_good` marks a page made for a shop's stock (migration 66): every
list, search, Auto-link, recent-pages list and sync read leaves it out unless
it asks for shop goods (`ListOptions.ShopGoods`); lookups by id still find it.
Export and import carry it. The Director's "Make it a full page" clears it.

`entities.owner_user_id` is different: it is the nullable, player-claimable
"this is my character" pointer (`ON DELETE SET NULL`). `campaign_members.role`
(`owner`/`scribe`/`player`) is the campaign-wide authority tier;
`campaign_members.character_entity_id` is an older per-member link to a
character. The member list (`ListMembers`) names the character a member owns
through `owner_user_id` and uses this link only for a member who owns none;
other players see a member's character there only when its page is visible to
every player (`RedactMemberCharacters`).

**Visibility model.** Two independent layers:
1. **Coarse:** `is_private` (legacy DM-only flag on `entities`) and `dm_only`
   (on `tags`, `entity_relations`) hide something from players outright.
2. **Fine-grained:** `entity_permissions` / `tag_permissions` grant `view` or
   `edit` to a `subject_type` (`role` / `user` / `group` / `public`) +
   `subject_id`. `entities.visibility` (`default`/`custom`) selects which mode
   applies. Grants are **additive only** — they can widen visibility (e.g.
   reveal a `dm_only` entity to one player via a tag grant) but never narrow
   it. `maps`, `map_markers`, `map_drawings`, `timelines`, `timeline_events`,
   `timeline_event_links`, `entity_notes` and
   `calendar_events` carry their own `visibility` enum plus a
   `visibility_rules` JSON `{allowed_users: [], denied_users: []}` for
   per-object overrides.

`entity_notes.audience` is a separate five-tier enum (`private`/`dm_only`/
`dm_scribe`/`everyone`/`custom`) — a per-note-author model layered on top of,
not a replacement for, entity-level visibility.

**Soft state.** Chronicle does not use a blanket `deleted_at` convention —
almost everything is hard-deleted via `ON DELETE CASCADE` from its parent. The
one soft-state field is `campaigns.archived_at` (NULL = active); an archived
campaign stays in the database and is excluded from active-campaign lists.

**JSON conventions.**
- Rich text: an `entry` / `content` / `body` JSON column (a TipTap/ProseMirror
  document) paired with a pre-rendered, pre-sanitized `*_html` column, which is
  what templates actually render via `templ.Raw`.
- `fields_data` / `field_overrides` on `entities` hold entity-type-specific
  custom field values.
- `settings`, `manifest`, `config_schema`, `config_json` hold free-form config
  blobs read by Go code, not queried with `JSON_EXTRACT` in practice.
- `visibility_rules` is always shaped `{allowed_users: [], denied_users: []}`
  when present.

## Core schema

Core tables are in `db/migrations/000001_baseline.up.sql` (idempotent, every
`CREATE TABLE IF NOT EXISTS`, ADR-028) plus numbered migrations after it,
tracked in `golang-migrate`'s `schema_migrations` table.

### Users & site

| Table | Purpose | Notable columns |
|---|---|---|
| `users` | Accounts | `email` UNIQUE; `password_hash` (argon2id); `totp_secret` (the authenticator key, AES-256-GCM under a key derived from `SECRET_KEY`)/`totp_enabled`; `is_admin`, `is_disabled`; `pending_email`/`email_verify_token` (email-change flow); `admin_nav_pins`, `view_prefs` JSON (the person's own pins and My view choices); `notify_prefs` JSON (which messages reach them on the bell and by email, `internal/notifyprefs`); `deleted_at` (set when the person deleted their own account: the row stays, emptied, disabled and named "Former member", because content references it); `guest_campaign_id` (set while the account is a guest: joined with a guest code, fenced to that one campaign, placeholder `guest+…@guest.invalid` email and no usable password; cleared when they keep the account); `last_seen_at` (when they last used Chronicle, in the browser or through a sync key, written at most once a day, used for an owner's "if you're away" hand-over); `email_proven_at` (when the email was shown to reach its owner: an emailed reset link used, an email change confirmed, or made by provider sign-in; NULL means never, and provider sign-in links an account by email only when it is set) |
| `user_recovery_codes` | Two-factor recovery codes, each good for one sign-in | `code_hash` (SHA-256 of the code without its dash); `used_at`; FK→`users` CASCADE |
| `oidc_settings` | The site's one sign-in provider (OpenID Connect), singleton | `id` CHECK = 1; `client_secret_encrypted` AES-256-GCM under a key derived from `SECRET_KEY`; `allow_signup`, `hide_password`; `last_test_*` (the admin's last test sign-in, cleared on save) |
| `user_identities` | Which provider account belongs to which Chronicle account | UNIQUE (`issuer`, `subject`); FK→`users` CASCADE; `email` as the provider gave it |
| `password_reset_tokens` | Forgot-password flow | `token_hash` UNIQUE; FK→`users` CASCADE; 1h expiry |
| `security_events` | Site-wide security audit log | `event_type`, `user_id`/`actor_id` nullable; `details` JSON; indexed by type/user/ip/actor + `created_at` |
| `site_settings` | Global key/value settings | `setting_key` PK |
| `smtp_settings` | Outbound email config (singleton) | `id` CHECK = 1; `password_encrypted` AES-256-GCM |
| `user_storage_limits` | Per-user upload/storage overrides | PK `user_id`; `bypass_*` columns for temporary admin-granted bypass |
| `update_health` | Per feature the running release changed (`internal/updatehealth`), how often it has been used and failed since this server first ran with it; feeds Site admin Home's Needs you | PK `feature_id` (an entry of `updatehealth.Changed`; rows for removed entries are ignored); `first_seen_at`; `uses`, `errors` (added to, so several servers share it); `last_error_at`, `last_error` (method, route template and message, no request data) |
| `admin_activity` | Site-wide log of changes made from the admin area, shown on the admin Home page | `actor_user_id` deliberately not a FK, so rows outlive the account; `action`, `target_type`/`target_id`/`target_label`; `detail` JSON |

### Campaigns & membership

| Table | Purpose | Notable columns |
|---|---|---|
| `campaigns` | A worldbuilding project | `slug` UNIQUE; `settings`/`sidebar_config`/`dashboard_layout`/`owner_dashboard_layout` JSON; `is_public`; `archived_at` (soft-archive); `join_code` UNIQUE (shareable invite link); `deleted_at`/`deleted_by`/`deleted_by_name` (site Trash, migration 48: every read filters `deleted_at IS NULL`, so a trashed campaign is 404 everywhere; the slug stays reserved); `purge_started_at` (set when the final delete begins, after which Undo is refused) |
| `campaign_members` | Campaign ↔ user, with role | composite PK `(campaign_id, user_id)`; `role` CHECK IN (`owner`,`scribe`,`player`); `character_entity_id` FK→`entities` SET NULL; `nav_pins` JSON (the member's own pinned sidebar row keys, NULL for none); `home_seen_at` DATETIME NULL (when the member last pressed "Mark as seen" on the home's "Since you were last here" block; NULL reads as the join time; only that button writes it) |
| `campaign_guest_codes` | One-use guest codes an owner makes on the People page | `code_hash` UNIQUE (SHA-256 of the code; the code itself is shown once and never stored); `note`; `expires_at` (7 days); `used_at`/`used_by` (claimed in one UPDATE, so two people can't both use a code); FK→`campaigns` CASCADE |
| `customize_drafts` | The owner's unsaved Customize work, one JSON object of named sections per owner per campaign | PK (`campaign_id`, `user_id`); `draft_json` MEDIUMTEXT (at most 1 MiB, checked in the service); `version` bumped on every write and echoed back by the writer (optimistic concurrency); FK→`campaigns` and `users` CASCADE |
| `campaign_member_look_picks` | One member's own pick for one part of the look in one campaign (`sheet`, `dmscreen`); honoured at render time only while the campaign's "who can change" setting still includes them | PK (`campaign_id`, `user_id`, `part`); `value` is the part's choice id, validated in the service; FK→`campaigns` and `users` CASCADE |
| `campaign_invites` | Email invitations | `token` UNIQUE; `role` CHECK IN (`player`,`scribe`); `expires_at`/`accepted_at` |
| `ownership_transfers` | Pending campaign-owner handoff | one pending per campaign (`campaign_id` UNIQUE); `token` UNIQUE; 72h expiry |
| `campaign_storage_limits` | Per-campaign upload/storage overrides | PK `campaign_id`; `bypass_*` columns |
| `campaign_groups` / `campaign_group_members` | Named member groups (a permission `subject_type`) | `UNIQUE(campaign_id, name)`; members table is a plain junction |
| `campaign_player_groups` | A campaign's named lists of players ("The Salt Crew") that a Director offers things to, such as a level-up extra; they grant no access to anything (the permission groups above do) | PK `id` CHAR(36); `UNIQUE(campaign_id, name)` (case-insensitive by collation); `name` VARCHAR(60); `user_ids` JSON array of user ids, no FK, so a member who left is skipped when the group is resolved; FK to `campaigns` CASCADE; at most 30 per campaign (enforced in the insert) |
| `trash_batches` | One row per admin file clean-up waiting in the site Trash (migration 48; lives in core because the media and campaign columns ship with it) | `kind`; `label`; `item_count`/`byte_count`; `state` (`trashed`/`restoring`/`purging`, moved by single conditional UPDATEs so Undo and purge exclude each other); `deleted_by_name` copied |
| `audit_log` | Per-campaign action log (create/update/delete) | `action`, `entity_type`, `entity_id`, `entity_name`, `details` JSON |

### Entity types & entities

| Table | Purpose | Notable columns |
|---|---|---|
| `entity_types` | Per-campaign content categories (Character, Location, ...) | `UNIQUE(campaign_id, slug)`; `fields`/`layout_json`/`dashboard_layout`/`pinned_entity_ids` JSON; `preset_category` (system-preset origin); `parent_type_id` self-FK (sub-types, SET NULL); `claimable` tri-state BOOLEAN (NULL = heuristic, see `isClaimableType`); `new_pages_hidden` tri-state TINYINT(1) (NULL = hidden; see `EntityType.NewPagesHidden`) |
| `entity_type_field_switches` | The owner's answer to a game system's one-time field switch for a category (entities `.ai.md`, "Game system field switch"); no row means unanswered | PK `entity_type_id` (FK cascade to `entity_types`); `state` `switched`/`dismissed`/`back`; `old_fields` JSON (the list switching back restores, NULL for a category made with the system's fields); `old_preset_category` |
| `entity_set_aside_values` | Per page, the values a field switch took off it, shown only to the DM team and restored on switching back | PK `entity_id` (FK cascade to `entities`); `field_values` JSON; kept out of `fields_data` so no egress path or whole-map save reaches them |
| `entities` | The core worldbuilding content unit | `UNIQUE(campaign_id, slug)`; `entity_type_id` FK; `parent_id` self-FK **or** `parent_node_id` FK→`sidebar_nodes` (mutually exclusive nesting); `owner_user_id` FK→`users` SET NULL (claim); `playable` bool (on the Characters page's roster with or without an owner; a claim sets it); `map_id` FK→`maps` SET NULL (cross-plugin FK added by maps plugin migration 005, since core can't reference a plugin table); `entry`/`entry_html`, `player_notes`/`player_notes_html` JSON+HTML pairs; `fields_data`/`field_overrides`/`popup_config` JSON; `search_text` FULLTEXT (backfilled from `entry_html`+`fields_data`); `visibility` enum; `is_private` legacy flag; `FULLTEXT(name)`; `deleted_at`/`deleted_by`/`trash_root_id` (Trash, ADR-060: every read excludes `deleted_at IS NOT NULL`); `entry_rev` (text revision for save clashes); `idx_entities_campaign_created (campaign_id, created_at)` serves the home's "new pages since" read; `revealed_at` DATETIME(6) NULL is set when a hidden page is shown to players (privacy off, a grant to someone new, or leaving custom for a non-private default), and `idx_entities_campaign_revealed (campaign_id, revealed_at)` serves the home's "Shown to you" read |
| `entity_versions` | A page's title and text history | FK→`entities` CASCADE; `kind` (`created`/`edit`/`restore`/`baseline`); `user_id` no FK (history outlives the account); `DATETIME(6)` times |
| `entity_aliases` | Alternate names an entity is searchable/linkable by | `UNIQUE(entity_id, alias)`; `FULLTEXT(alias)` |
| `sidebar_nodes` | Pure organizational folders in the sidebar tree (no page content) | `node_type` enum(`folder`); self-nestable via `parent_id` |
| `sidebar_child_orders` | How a sidebar list orders its rows when not A to Z (migration 59) | PK `(campaign_id, container_kind, container_id)`; `container_kind` enum(`category`,`folder`,`page`); `container_id` is the type id as text or the folder's or page's id (no FK); `mode` enum(`hand`,`new`); campaign FK CASCADE |
| `sidebar_pins` | Pages the Director team pinned: each leads its own sidebar list, above a thin rule (migration 69) | PK `(campaign_id, entity_id)`; `position` orders the pins (a new pin goes last); `updated_by` no FK; FKs to `campaigns` and `entities` CASCADE |
| `entity_favorites` | Per-user sidebar bookmarks | composite PK `(user_id, entity_id)` |
| `saved_filters` | Per-user saved tag-filter presets | `tag_slugs` JSON array |

### Entity content, tags & permissions

| Table | Purpose | Notable columns |
|---|---|---|
| `entity_posts` | Entity-scoped sub-pages/journal posts, shared by all members | `entry`/`entry_html`; `is_private` (DM-only post) |
| `entity_notes` | Per-author, per-entity notes with a 5-tier audience ACL | `audience` enum(`private`,`dm_only`,`dm_scribe`,`everyone`,`custom`); `shared_with` JSON (only when `audience='custom'`); `body`/`body_html` |
| `entity_permissions` | Fine-grained view/edit grants on one entity | `UNIQUE(entity_id, subject_type, subject_id)`; `subject_type` enum(`role`,`user`,`group`,`public`); `permission` enum(`view`,`edit`) |
| `entity_relations` | Typed links between two entities | `UNIQUE(source_entity_id, target_entity_id, relation_type)`; `reverse_relation_type`; `metadata` JSON; `dm_only` |
| `tags` | Per-campaign labels, nestable | `UNIQUE(campaign_id, slug)`; `dm_only` |
| `entity_tags` | Entity ↔ tag junction | composite PK |
| `tag_permissions` | Visibility grant carried by a tag — widens visibility for any entity bearing it | `UNIQUE(tag_id, subject_type, subject_id)`; same `subject_type` enum as `entity_permissions`; `created_by` has no FK (deleting the granter must not cascade-delete the grant) |

### Notes (campaign floating panel)

| Table | Purpose | Notable columns |
|---|---|---|
| `notes` | Journal notes (no page) and per-page jots, with folders and live-edit locking | `parent_id` self-FK (folder nesting); `is_folder`; `content` JSON (legacy block array) + `entry`/`entry_html`; audience in `is_shared` (party) / `shared_with` JSON user ids / `shared_with_gm`; `archived_at`; `linked_note_id` (jot → Journal note, no FK); `locked_by`/`locked_at` (edit lock) |
| `note_versions` | Snapshot history on each save | FK→`notes` CASCADE; mirrors `notes`' content columns |
| `note_attachments` | Audio + transcript attachments on a note | `duration_secs`, `transcript` LONGTEXT |
| `note_pictures` | Which notes hold which note pictures; a note picture opens only for someone who can read a note bound here | PK `(media_id, note_id)`; FK→`media_files` and `notes` CASCADE; written when the uploader saves the note, removed when a save no longer contains the picture |
| `notes_app_grants` | A player's grant for an outside app (the Foundry notebook) to use their notes in one campaign | stores only the token's SHA-256; `origin`, `last_used_at`, `revoked_at` |

### Templates & prompts

| Table | Purpose | Notable columns |
|---|---|---|
| `content_templates` | Pre-filled editor content for entity creation | global (`is_global`, `campaign_id` NULL) or per-campaign; optional `entity_type_id` scope |
| `worldbuilding_prompts` | Guided writing prompts | same global/per-campaign, optional per-type shape as `content_templates` |
| `layout_presets` | Reusable entity-page layout configs | `layout_json` (same shape as `entity_types.layout_json`); `is_builtin` (protected from edit/delete) |

### Shop & inventory

| Table | Purpose | Notable columns |
|---|---|---|
| `shop_transactions` | Historical record of purchases/sales/transfers/gifts between entities | `transaction_type`; `price_paid` (display string) + `price_numeric` DECIMAL (aggregation); `instance_id` FK→`inventory_instances` (nullable) |
| `inventory_instances` | Named item collections ("Party Loot", a shop's stock) | `UNIQUE(campaign_id, slug)` |
| `inventory_items` | Instance ↔ entity junction with quantity | `UNIQUE(instance_id, entity_id)` |
| `shop_rooms` | A shop page's walk-in room layout | PK `shop_entity_id` FK→`entities` CASCADE; `layout` LONGTEXT (a normalized JSON document; goods stay in `entity_relations`) |
| `shop_purchase_requests` | A player's ask to buy a basket outside downtime, answered by the GM | `basket` JSON; `quoted_total` + `quoted_currency` (the price the player saw); `status` enum(`pending`,`applied`,`declined`,`failed`); `buyer_entity_id` is the character paying |

### Stashes & downtime

| Table | Purpose | Notable columns |
|---|---|---|
| `stashes` | A shared hoard of items and money, outside any character | `UNIQUE(campaign_id, name)`; `money` DECIMAL with `CHECK (money >= 0)` |
| `stash_viewers` | Which characters may see a stash | composite PK `(stash_id, character_entity_id)`; both FKs CASCADE |
| `stash_items` | Items held by a stash | composite PK `(stash_id, item_entity_id)`; `CHECK (quantity > 0)` |
| `item_moves` | Ledger of every item or money move between characters and stashes, and the GM's answers to requests | `kind` enum(`item`,`money`); `from_kind`/`to_kind` enum(`character`,`stash`); `status` enum(`applied`,`pending`,`declined`,`failed`); `requested_by`, `decided_by` carry no FK |
| `campaign_downtime` | Whether the campaign's downtime is open (players may move and buy without asking) | PK `campaign_id`; `is_open`; absent row = closed |

### Rulebook edits

| Table | Purpose | Notable columns |
|---|---|---|
| `campaign_book_chapters` | A campaign's own chapters in an installed system's Rulebook | PK `(campaign_id, system_id, chapter_id)`; `director` marks a Director-only chapter; ids start `house_` |
| `campaign_book_pages` | The campaign's edited or added pages in those chapters | `page_json`; `package_index` (0-based position of the package page it replaces, NULL for a page the campaign added); `base_hash` (hash of the package page it was copied from, so a later package change is noticed) |

### Campaign system entries

| Table | Purpose | Notable columns |
|---|---|---|
| `campaign_system_entries` | A campaign's own pick-list entries (ancestry, kit, culture, class...) for its game system, kept apart from the package's data | `UNIQUE(campaign_id, system_id, field_key, slug)`; `visibility` enum(`everyone`,`directors`,`character`); `for_entity_id` the character page a `character` entry is kept to (no FK: a deleted character leaves the entry with Directors); `properties` JSON (flat scalars); `description` sanitized HTML; `status` enum(`accepted`,`draft`,`sent`) and `review_note`: a player's entry stays a draft only its writer and Directors see until a Director accepts it; `created_by` carries no FK; `stands_for` the standard entry's slug this entry takes the place of, set only by a Director's tie (`UNIQUE(campaign_id, system_id, field_key, stands_for)`: one stand-in per standard entry), `stands_for_seen` that standard entry as JSON when tied or last marked seen; FK to `campaigns` CASCADE |
| `campaign_system_left_out` | Standard entries a campaign does not offer; their names still answer with the Director's `sentence` | PK `(campaign_id, system_id, field_key, slug)`; `created_by` no FK; FK to `campaigns` CASCADE |
| `campaign_choice_pins` | Pick-list entries the Director team pinned to the top of a hero pick list, in pin order (migration 69) | PK `(campaign_id, system_id, field_key, entry_key)`; `entry_key` VARCHAR(160) is `package:<slug>` or `campaign:<entry id>`, so the two can never name each other; `position` orders the pins; `updated_by` no FK; FK to `campaigns` CASCADE |
| `campaign_card_looks` | The card border a campaign's owner gives a game system's own entry (package entries, derived subclasses included) in the hero creator; no row means the game system's own look, a row with `border` `''` means no border. A campaign's own entry keeps its border in its own `card_border` / `card_colour` properties instead | PK `(campaign_id, system_id, field_key, entry_key)`; `entry_key` VARCHAR(150) is a package slug or a derived `parent--child` key, and the service refuses a longer one; `colour` `''` = the border's own, else lower-case `#rrggbb`; `updated_by` no FK; FK to `campaigns` CASCADE |
| `campaign_system_entry_names` | Old names of renamed campaign entries, which heroes and links still resolve through | `UNIQUE(campaign_id, system_id, field_key, name)` (an old name is not given to another entry until freed); `entry_id` FK→`campaign_system_entries` CASCADE |
| `campaign_system_entry_notes` | Lines a Director told the players about a change to an entry | `INDEX(campaign_id, entry_id, created_at)`; `line` VARCHAR(300); `entry_id` FK→`campaign_system_entries` CASCADE |
| `campaign_entry_grants` | A Director's permission for one player to write one entry of their own for a pick list | `UNIQUE(campaign_id, system_id, field_key, user_id)`; `budget` the points total the player's entry gets (0 = none); `entry_id` set when used (no FK; renewing clears it); FK to `campaigns` and `users` CASCADE |

### Media, addons & extensions

| Table | Purpose | Notable columns |
|---|---|---|
| `media_files` | Uploaded file metadata | `content_hash` (sha256, per-campaign dedup — `INDEX(campaign_id, content_hash)`); `thumbnail_paths` JSON; `usage_type`; `trash_batch_id` (migration 48: set while the file sits in a Trash file clean-up batch; the file stays on disk until the batch is purged); `deleted_at` (migration 60: set while a campaign picture sits in its campaign's Trash; it still opens until the purge) |
| `page_files` | Which page a `page_file` media file is attached to (migration 46) | `media_id` PK FK→`media_files` CASCADE; `entity_id` FK→`entities` CASCADE; `campaign_id`; `gm_only` |
| `entity_places` | Extra places a page is listed in the page tree (migration 49); `entities.parent_id` stays the page's one real home | PK `(entity_id, parent_entity_id)`, both FK→`entities` CASCADE; `campaign_id`; `sort_order`; `created_by` (no FK) |
| `addons` | Registry of installable features (systems/widgets/integrations/plugins) | `slug` UNIQUE; `category` enum; `status` enum(`active`,`planned`,`deprecated`); seeded by the baseline migration so the registry exists even if a plugin's own schema migration fails |
| `campaign_addons` | Per-campaign addon enablement | `UNIQUE(campaign_id, addon_id)`; `config_json` (the `"setup"` key holds extension-settings wizard state, ADR-043) |
| `extensions` | Installed WASM extension manifests | `ext_id` UNIQUE; `manifest` JSON |
| `campaign_extensions` | Per-campaign extension enablement | composite PK; `applied_contents` JSON |
| `extension_provenance` | Which records an extension created, for clean removal | `(table_name, record_id)` indexed |
| `extension_data` | Extension-owned key/value data, namespaced | `UNIQUE(campaign_id, extension_id, namespace, data_key)` |
| `extension_schema_versions` / `plugin_schema_versions` | Applied-version ledgers, written by the extension and plugin migration runners respectively | composite PKs `(extension_id/plugin_slug, version)`; read only by those runners, not by product features |

## Plugin schema

Each plugin registers with `addPluginSchema(rank, slug, fs)` from an `init` in
`cmd/server/plugin_schemas.go`; ranks set the run order.

### bestiary (`internal/plugins/bestiary/migrations/`)

Community-shared creature stat blocks, instance-wide (not campaign-scoped).

| Table | Purpose | Notable columns |
|---|---|---|
| `bestiary_publications` | A published/draft stat block | `slug` UNIQUE; `statblock_json`; `visibility` enum(`draft`,`published`,`unlisted`,`archived`,`flagged`); `system_id` DEFAULT `''` (must come from the publishing campaign's own system, not a hard-coded fallback); `FULLTEXT(name, description)`; `prior_visibility` (state to restore after moderation); `legacy_escaped_text` (1 = text escaped by the old write path, cleared by the boot reconciler) |
| `bestiary_ratings` | 1–5 star rating + review text | `UNIQUE(user_id, publication_id)` |
| `bestiary_favorites` | Per-user favorites | composite PK |
| `bestiary_imports` | Which campaigns imported a publication, and the resulting entity | `UNIQUE(publication_id, campaign_id)` |
| `bestiary_flags` | Per-user abuse flags (dedups repeat flags) | composite PK `(user_id, publication_id)` |
| `bestiary_moderation_log` | Moderator action history | `action` enum(`approve`,`flag`,`unflag`,`archive`,`restore`) |

### calendar (`internal/plugins/calendar/migrations/`)

`019_calv5_clean_slate` emptied `calendars` and `calendar_events` and dropped
every other calendar table; `020_calv5_schema` onward is V5 (#741). `019` and
its two siblings are one-way (`docs/deployment.md` §6). `sessions` and
`timelines` hold foreign keys into `calendars` and `calendar_events`. Behaviour:
`internal/plugins/calendar/.ai.md`.

| Table | Purpose | Notable columns |
|---|---|---|
| `calendars` | A campaign's calendar | visibility columns; real-world date anchor and time zone; `hemisphere`, `forecasts_enabled`, `month_starts_new_week`; era look: `era_colors_on`, `era_feel`, `era_intensity`, `era_speed` (migration 024); `ask_when_day_passes` (migration 031) |
| `calendar_months`, `calendar_weekdays` | The year's shape | `sort_order`; months carry `is_intercalary`, `leap_year_days`; weekdays `is_rest_day` |
| `calendar_moons`, `calendar_seasons` | Moons (cycle, offset, look, `hidden_from_players`, `lore_entity_id` (migration 026), `phase_mode` `cycle`/`manual`, `state_names` JSON; migration 029) and seasons (start/end month and day) | per calendar, FK CASCADE |
| `calendar_moon_marks` | Days the Director set a manual moon's state; a mark holds until the next | PK `(moon_id, year, month, day)`; `state`; `shown` (players see it); FK→`calendar_moons` CASCADE |
| `calendar_moon_reveals` | The days a hidden moon is shown to players (migration 033): `kind` `days` (start..end) or `event` (`event_id`, every day the event spans, every occurrence) | `calendar_id`, `moon_id`, `event_id` FKs CASCADE |
| `calendar_eras` | Named stretches of years | `start_*`/`end_*`; look: `color`, `color_2`, `style`, `feel`; `lore_entity_id`, `dm_note`, `hidden_until_begins` (migration 024) |
| `calendar_cycles`, `calendar_cycle_entries`, `calendar_festivals` | Repeating year-cycles and their entries; named festival days | `cycle_length`; festival `month`/`day` or `after_month` |
| `calendar_event_kinds` | Per-campaign kinds of event (name, icon, colour, default announcement) | `UNIQUE`-slug per `campaign_id` |
| `calendar_events` | Events | `kind_id`, `announced`, `payload` JSON; `recurrence_rule` JSON, the "repeats by rule" shape (migration 022); what became of it: `status` (`planned`/`happened`/`moved`/`called_off`), `outcome` (the line on what happened), `moved_from_year/month/day` (migration 031) |
| `calendar_event_overrides` | Skip or move one occurrence of a repeating event | PK `(event_id, occurrence_year, occurrence_month, occurrence_day)`; `action` enum(`skip`,`move`) with `new_*` date |
| `calendar_event_rolls` | An event that rolls when it happens | PK `event_id`; `config` JSON (dice or rolling table, result bands, roll-on-arrival), validated in the service; FK→`calendar_events` CASCADE |
| `calendar_event_roll_nights` | One stored result per occurrence date | PK `(event_id, year, month, day)`; `total`/`faces` (dice) or `entry` (a table's entry, or a dice result's name the Director picked); `source`; `locked` keeps a re-roll from replacing it; `told` NULL = follow the result's own setting |
| `calendar_weather` | The calendar's current-weather snapshot | one row per calendar |
| `calendar_weather_days` | Weather for one date, generated or set by hand | PK `(calendar_id, year, month, day)`; `source` (`manual` by default); `locked` keeps Generate from replacing it (migration 025) |
| `calendar_place_weather_days` | Weather for one date at one place with a climate of its own | PK `(calendar_id, place_id, year, month, day)`; same columns, `source` and `locked` as `calendar_weather_days`; FK→`entities` CASCADE (migration 032) |
| `calendar_party_places` | Where the party is from a day on; each move holds until the next | PK `(calendar_id, year, month, day)`; `place_id` NULL = everywhere else; FK→`entities` SET NULL (migration 032) |
| `calendar_weather_settings` | The world's climate and how long weather lasts | PK `calendar_id`; `climate`, `continuity`, `kinds` (the owner's own kinds of weather), `forecast_days` (migration 025) |
| `entity_era_links`, `entity_event_links` | Pages tied to an era or an event | `participation_role` |
| `entity_era_versions` | A page's version for one era: only what changes there (migration 027) | PK `(entity_id, era_id)`, both FK CASCADE; `name`, `image_path`, `entry`/`entry_html`/`entry_rev`, `fields_data` (changed values only); NULL means "as the usual page" |

### maps (`internal/plugins/maps/migrations/`)

| Table | Purpose | Notable columns |
|---|---|---|
| `maps` | A campaign map image + viewer config | `image_id` FK→`media_files` SET NULL; `grid_*`/`background_color`/`initial_view_*`/`initial_zoom`; `foundry_scene_id` (Foundry sync); `display_settings` JSON nullable (frame/pins/kinds/grid/opening view/draw gate, validated in the service, NULL = all defaults; migration 007); `deleted_at` (migration 011: set while the map sits in its campaign's Trash; every map read leaves it out) |
| `map_campaign_settings` | Campaign-wide default map frame | `campaign_id` PK, FK→`campaigns` CASCADE; `frame_style` (no row = `atlas`) |
| `map_markers` | Pins on a map | `x`/`y` percentage 0–100; `entity_id` FK→`entities` SET NULL; `linked_map_id` FK→`maps` SET NULL (the map the pin opens; same campaign, never its own map, checked in the service; migration 010); `pin_category`; `visibility`/`visibility_rules`; `foundry_id` |
| `map_layers` | Ordered drawing/token/fog layers | `layer_type`; `is_visible`/`is_locked`/`opacity` |
| `map_drawings` | Freehand/shape/text/shadow drawings, arrows, highlighter strokes, numbered steps, speech bubbles and pictures on a layer | `points` JSON; `visibility`/`visibility_rules`; `foundry_id`; `image_id` (picture's media file, no FK), `crop` JSON, `sort_order` (migration 008, pictures only) |
| `map_tokens` | Positioned tokens (often an entity's avatar) | `entity_id` FK SET NULL; `bar1/2_value/max`, `aura_*`, `light_*`, `vision_enabled/range` (Foundry-parity fields); `status_effects`/`flags` JSON; `foundry_id` |
| `map_fog` | Explored/unexplored fog-of-war polygons | `points` JSON; `is_explored` |
| `map_hex_layers` | A map's hex layer (at most one per map, on when `display_settings` grid type is hex) | PK `map_id` FK→`maps` CASCADE; `anchor_drawing_id` (a picture on the map, no FK); `fog_enabled`; `party_col`/`party_row`; `miles_per_hex`, `miles_per_day`; `storm_test_id`, `storm_region_id` (what the sandstorm follows, no FK); `version` |
| `map_hex_cells` | Painted hexes, sparse (an unpainted hex has no row) | PK `(map_id, col, row)`, FK→`maps` CASCADE; `terrain` (VARCHAR checked in Go), `piece`, `road`/`river`/`trail` (nullable six-bit side masks, bit i = neighbour i in `Neighbors()` order, 0 = a dot; lie on top of the terrain; range checked in Go; migration 012), `name`, `notes`, `explored`; `updated_by` (no FK). A row with any line is not empty |

`entities.map_id` FKs `maps.id` (constraint added by maps migration 005, since
core migrations cannot reference a plugin table on a fresh DB).

### sessions (`internal/plugins/sessions/migrations/`)

| Table | Purpose | Notable columns |
|---|---|---|
| `sessions` | A scheduled game session | `calendar_id` FK→`calendars` SET NULL ; `notes`/`notes_html`, `recap`/`recap_html`; `scheduled_date`/`scheduled_time`/`scheduled_tz` (organizer's IANA zone, nullable); `deleted_at` (soft delete); `recap_posted_at` (set when the recap first goes from empty to written, never moved by later edits; NULL for older recaps); `calendar_event_id` UNIQUE, FK→`calendar_events` SET NULL (the Session event a night was made from; NULL for any other night; set at creation only); `is_recurring`+`recurrence_*` |
| `session_entities` | Entities linked to a session | `UNIQUE(session_id, entity_id)`; `role` (mentioned/encountered/key) |
| `session_attendees` | Per-user RSVP status | `UNIQUE(session_id, user_id)`; `status` (invited/accepted/declined/tentative); `note` (≤140), `excluded_from_count`, `needs_recheck` |
| `session_occurrence_rsvps` | Per-night RSVPs for a repeating session (a non-recurring session uses `session_attendees`) | `UNIQUE(session_id, user_id, occurrence_date)`; `status` (default `invited`), `note`, `excluded_from_count`, `needs_recheck`, `responded_at` |
| `session_occurrence_skips` | One night taken out of a repeating session, usually because it was moved to another day | PK `(session_id, occurrence_date)`, FK CASCADE; `moved_to_session_id` FK→`sessions` SET NULL (the one-off night it became) |
| `session_reschedule_suggestions` | A member's "suggest another time" answer from an RSVP email link | `session_id`, `user_id` FK CASCADE; `occurrence_date` set only for one night of a repeating series; `suggested_date`, `suggested_time`, `note` |
| `session_calendar_feed_tokens` | One private, replaceable calendar-feed link per campaign member | `UNIQUE(token)`, `UNIQUE(campaign_id, user_id)` |
| `session_calendar_feed_settings` | Owner kill switch for the feed, per campaign | PK `campaign_id`; `enabled` — no row means enabled |
| `session_rsvp_tokens` | Single-use email RSVP links | `token` UNIQUE; 7-day expiry |
| `member_availability` | Recurring per-member weekly free/busy blocks | zone-local wall-clock (`day_of_week`, `start_minute`, `end_minute`, `tz`) — never UTC, so DST doesn't shift it; `week_parity` (0=every week, 1/2=alternating tracks, 11-15=every week but one week of the month) |
| `availability_exceptions` | One-off date overrides to the recurring pattern | `on_date` + zone-local wall-clock, same shape as `member_availability` |
| `member_availability_status` | "Has this member answered at all?" (distinct from "answered and is free") | composite PK `(campaign_id, user_id)`; `answered_at` |
| `slot_proposals` | A DM's scheduling proposal (title + candidate slots) | `status` (open/closed) |
| `slot_proposal_options` | A candidate slot on a proposal | `starts_at_utc`/`ends_at_utc` — UTC instants (unlike the wall-clock availability tables); `ordinal` display order |
| `slot_proposal_responses` | Per-option per-user yes/no/maybe | `UNIQUE(option_id, user_id)`; own table, deliberately not `session_attendees`, to keep it out of campaign/export egress |
| `slot_proposal_tokens` | Single-use email response links, mirrors `session_rsvp_tokens` | `token` UNIQUE |
| `session_night_sightings` | Who the party saw on which game night | `UNIQUE(session_id, occurrence_date, entity_id)`; `state`; `source`; a `not_seen` row keeps a dismissed suggestion dismissed |
| `session_night_entries` | Which Journal note is a member's entry for a night | PK `(session_id, occurrence_date, user_id)`; `note_id` UNIQUE, no FK so a deleted entry is not remade |
| `session_night_bells` | Game-night bell items already sent (claimed before writing, so no double send) | PK `(session_id, occurrence_date, user_id, kind)` |
| `session_event_dismissals` | Calendar Session events hidden from the Game nights strip with "Not this one" | PK `(campaign_id, calendar_event_id)`; `dismissed_by` SET NULL; rows cascade from the campaign and the event |
| `notifications` | Generic in-app notification store | `user_id`; `campaign_id` nullable; `type`/`payload`/`link`; `read_at` NULL = unread |

### timeline (`internal/plugins/timeline/migrations/`)

| Table | Purpose | Notable columns |
|---|---|---|
| `timelines` | A visual timeline (per campaign, optionally tied to a calendar) | `calendar_id` FK→`calendars` SET NULL (the create form's calendar picker lists the campaign's calendars; creation checks the calendar is in the same campaign); `visibility`/`visibility_rules`; `zoom_default` |
| `timeline_event_links` | Links a calendar event onto a timeline | FK→`calendar_events` CASCADE; `display_order`, `visibility_override`, `label`/`color_override` |
| `timeline_entity_groups` / `timeline_entity_group_members` | Named entity groupings shown on a timeline | plain parent + junction |
| `timeline_events` | Standalone timeline events (not calendar-linked) | `year`/`month`/`day` (+ `end_*`); `entity_id` FK SET NULL; `visibility`/`visibility_rules`; `is_recurring`+`recurrence_type` |
| `timeline_event_connections` | Drawn connector lines between two events/links | `source_id`/`target_id` + `source_type`/`target_type` (`event` or `link`, not FK-typed — polymorphic); `style` (solid/dashed/dotted/arrow) |

### syncapi (`internal/plugins/syncapi/migrations/`)

REST API for external tools (Foundry VTT); wire contract: `API-CONTRACT.md` in the Foundry module repo.

| Table | Purpose | Notable columns |
|---|---|---|
| `api_keys` | Bearer tokens scoped to a campaign | `key_hash` (bcrypt), `key_prefix` UNIQUE (14 chars for new keys, 8 for older ones); `permissions`/`ip_allowlist` JSON; `device_fingerprint`/`device_bound_at` (the Foundry world the key is locked to); `pending_device_fingerprint`/`pending_device_ip`/`pending_device_at` (latest refused other world, waiting for the owner); `vtt_tag` (cosmetic, e.g. "foundry"); `module_version` (nullable, self-reported by the VTT module in `X-Chronicle-Module-Version`) |
| `api_request_log` | Per-request audit trail | `api_key_id`, `status_code`, `duration_ms`, indexed by key/campaign/created/ip/status |
| `sync_mappings` | Chronicle object ↔ external-tool object, bidirectional | `UNIQUE(campaign_id, chronicle_type, chronicle_id, external_system)`; `sync_version` (conflict detection) |
| `api_ip_blocklist` | Admin-managed IP blocks for the REST API | `expires_at` nullable (permanent if NULL) |
| `api_security_events` | Auth failures, IP blocks, device mismatches, rate-limit hits | `resolved`/`resolved_by`/`resolved_at` |
| `sync_changes` | The change feed Foundry reads on connect (`GET /sync/changes`) | `seq` autoincrement is the cursor; `resource_type`, `resource_id`, `op` enum(`created`,`updated`,`deleted`); rows are pruned by age |
| `sync_change_watermarks` | How far the feed was pruned, so a stale cursor is told to resync | PK `campaign_id`; `pruned_through` |
| `sync_calendar_date_beacons` | Per-campaign "date Foundry last saw / last applied" | PK `campaign_id`; `last_served_*` (a Bearer-authed GET was served) vs `applied_*` (Foundry confirmed it set its own date via `POST .../confirm`) — distinct claims, filled independently. |
| `sync_events` | Sync history: one row per thing that synced, either direction, read by Campaign settings › Sync history and the module's History tab | `direction` enum(`to_chronicle`,`to_foundry`,`link`); `reported_by` enum(`chronicle`,`client`); `parent_id` groups a catch-up run's steps; names, ids, call and answer only, never page text; `was_value` is what a change replaced, in words (a date push's old date); pruned after 90 days |
| `foundry_monster_lists` | The monsters Foundry last reported, one row per campaign | PK `campaign_id`; `monsters` MEDIUMTEXT JSON; `truncated`; `reported_at` (stale rows pruned); display text only |
| `foundry_monster_matches` | The DM's choices for a creature page vs. a same-named Foundry monster | PK `(campaign_id, entity_id)`; `monster_name`/`monster_pack` (hand match), `use_numbers` (`foundry`/`page`/empty), `not_same` JSON names |
| `foundry_scenes` / `foundry_scene_reports` | Scenes in the campaign's Foundry world; the report row separates "no scenes" from "never reported" | scenes PK `(campaign_id, scene_id)`; `name`, `folder`, `is_active`, `in_navigation`; each report replaces both |
| `foundry_players` | Players in Foundry: the GM's Foundry client's latest list of the world's users, read by the owner's Foundry page and People page | PK (`campaign_id`, `foundry_user_id`); `member_user_id` only when a campaign member; `foundry_name` ≤100, `last_failure` ≤200; each report replaces the campaign's rows; pruned 30 days after the last report |

### packages (`internal/plugins/packages/migrations/`)

| Table | Purpose | Notable columns |
|---|---|---|
| `packages` | Installed/available external packages (systems, Foundry modules) | `type` enum(`system`,`foundry-module`); `slug` UNIQUE; `auto_update` enum; `status` enum(`pending`,`approved`,`rejected`,`archived`,`deprecated`) — submission/review workflow; `last_error`/`last_error_at` (durable failure record, survives restarts) |
| `package_versions` | Version history from GitHub releases | `UNIQUE(package_id, version)`; `prerelease` flag |
| `campaign_package_updates` | One campaign's update choice for one package | `PRIMARY KEY(campaign_id, package_id)`; `update_mode` enum(`automatic`,`pinned`,`approve_first`); `version` (the version a game-system campaign stays on); `held_version` (a newly installed version awaiting approval, any package type). No row = automatic. The Foundry module keeps its mode and pin in the campaign settings, so only `held_version` is used on its rows |

### foundry_vtt (`internal/plugins/foundry_vtt/migrations/`)

| Table | Purpose | Notable columns |
|---|---|---|
| `foundry_vtt_campaign_tokens` | Per-campaign Foundry sync token/rotation state | PK `campaign_id`; `token_version`, `rotated_at` |

### widgetbindings (`internal/plugins/widgetbindings/migrations/`)

| Table | Purpose | Notable columns |
|---|---|---|
| `widget_bindings` | Generic host ↔ widget-type ↔ data-instance binding | **FK-free by design** — `host_id`/`instance_id` are polymorphic (e.g. host = an entity now, a dashboard later; instance = a calendar now, a map/timeline later), so no single FK target exists; referential integrity is enforced in the binding service, not the schema. `UNIQUE(campaign_id, host_type, host_id, widget_type)` |

### systemstate (`internal/plugins/systemstate/migrations/`)

| Table | Purpose | Notable columns |
|---|---|---|
| `entity_system_state` | Per-page JSON documents a game-system package's widget keeps (e.g. a negotiation tracker) | `PRIMARY KEY (entity_id, system_id, state_key)`; FKs to `entities`, `campaigns` (both `ON DELETE CASCADE`) and `users` (`updated_by`, `ON DELETE SET NULL`); `public_data` (any viewer of the page) and `gm_data` (DM team only) are separate JSON columns so a partial write replaces one half |
| `campaign_system_state` | The campaign-wide twin: one document per campaign, system and key (e.g. the XP a D&D party handles) | `PRIMARY KEY (campaign_id, system_id, state_key)`; FKs to `campaigns` (`ON DELETE CASCADE`) and `users` (`updated_by`, `ON DELETE SET NULL`); the same two halves |

### quests (`internal/plugins/quests/migrations/`)

| Table | Purpose |
|-------|---------|
| `quests` | One JSON sheet per page (`entity_id` PK), `version` for edit conflicts |
| `quest_board_pages` | Board and ledger looks for a place page |
| `quest_board_type_looks` | Board and ledger looks for a category (entity type); FK cascade |
| `quest_boards` | Boards on a place page or a category: exactly one of `entity_id` / `entity_type_id` is set; `who` = dm/scribe/all, `sort_order` |
| `quest_board_items` | Pins: notice/note/page/map/string; `owner_user_id`, `by_dm`, `hidden`, `ref_id` (no FK) |

### dmscreen (`internal/plugins/dmscreen/migrations/`)

| Table | Purpose |
|-------|---------|
| `dm_screen_board_items` | The DM Screen's Adventures section: `kind` = page/note; a pin has `entity_id` (unique per campaign; FK cascade to `entities` and `campaigns`), a note has `body` (500 characters); `created_by` carries no FK |

### entities standing (`internal/plugins/entities/migrations/`, registry slug `entity_standing`)

| Table | Purpose |
|-------|---------|
| `entity_standings` | How a page feels about the party or one character (the Standing block): one row per `(entity_id, subject_key)`; `subject_key` is `''` for the party, else the character's page id (no FK, so the party shares the unique key; reads join the live page, so a deleted or trashed character's row is never shown); `level` 0-4 (Hostile..Trusted), set by the Director; FK cascade to `entities` and `campaigns`; `updated_by` carries no FK |
| `entity_standing_reasons` | The Director's explanations, newest first: `direction` (`up`/`down`/`none`, checked by the service), `reason` (90 characters), `when_label` (30), `dm_only`; FK cascade to `entity_standings`; at most 300 per standing; `created_by` carries no FK |
| `entity_standing_settings` | Whether players see a page's standing at all: PK `entity_id`, `players_see` (a page with no row lets them); FK cascade to `entities` and `campaigns` |

### practice heroes (`internal/plugins/entities/practiceschema/migrations/`, registry slug `entity_practice`)

| Table | Notes |
|---|---|
| `practice_heroes` | A player's practice heroes (`001_practice_heroes`): `user_id` is the maker (no FK, so removal hooks delete a person's rows without being blocked); `name`, `picks_json` (the creator's `{fieldKey: {name, options}}` map as validated, never derived fields), `level` (carried from a copied hero, else NULL), `copied_from_name`; `ask_status` `''`/`waiting`/`declined` (checked by the service), `ask_note` (a Director's note when declining), `asked_at`; at most 3 per `(campaign_id, user_id)`, enforced by the repository's conditional insert; FK cascade to `campaigns`. Not an `entities` row on purpose |

### hero changes (`internal/plugins/entities/herochangeschema/migrations/`, registry slug `hero_changes`)

| Table | Notes |
|---|---|
| `hero_change_state` | What decides when a player may change their hero's picks beyond the campaign's rule (`hero_changes` in the campaign settings JSON, `campaigns.HeroChangeRule`): PK `entity_id`; `level` and `level_at` are the level the hero last reached and when, written by a field observer as the `level` field goes up; `reopened_until` is a Director's exception for this hero, `reopened_by` who gave it (no FK). A hero with no row has no recorded level-up and no exception. FK cascade to `entities` and `campaigns` |

### companions (`internal/plugins/entities/companionschema/migrations/`, registry slug `entity_companions`)

| Table | Notes |
|---|---|
| `entity_companions` | A companion page tied to one hero page: PK `companion_id` (so a companion has one hero; a hero may have several), `hero_id`, `campaign_id`, `tied_by` (no FK), `created_at`. Indexes on `campaign_id` and `hero_id`. FK cascade to `entities` (both ends) and `campaigns`. The companion's `entities.owner_user_id` is kept equal to the hero's, with `playable = 0`, by the reconcile in `companions.go`; the lists drop companion ids so a companion is never a second hero |

### page layouts (`internal/plugins/entities/layoutschema/migrations/`, registry slug `page_layouts`)

| Table | Notes |
|---|---|
| `entity_type_page_layouts` | A category's named layouts besides its main one: PK `entity_type_id`, `doc` is the JSON `PageLayouts` (`mainName`, `claimed`, `extra` of `{key, name, layout}`), checked by `PageLayouts.Check` and `ValidateLayout`; FK cascade to `entity_types` and `campaigns` |
| `entity_page_layouts` | The layout a page chose: PK `entity_id`, `layout_key` (a named layout's key or `main`); no row means it follows its category; FK cascade to `entities` and `campaigns` |

### page pins (`internal/plugins/entities/pinschema/migrations/`, registry slug `page_pins`)

| Table | Notes |
|---|---|
| `page_pins` | Pages the Director pins for everyone on the campaign home's Pinned Pages widget: PK `(campaign_id, entity_id)`, `created_at` is the pin order, at most 12 live pins a campaign (checked by the service); reads join the live page, so a trashed page drops off and comes back if restored; FK cascade to `entities` and `campaigns`; `pinned_by` carries no FK. Each member's own pins are their stars, `entity_favorites` |

### pageblocks (`internal/plugins/pageblocks/migrations/`)

| Table | Purpose |
|-------|---------|
| `page_block_content` | One JSON document per (page, layout block): `PRIMARY KEY (entity_id, block_id)`, `kind` (`read_aloud`/`page_table`/`page_steps`/`page_checklist`/`page_map`), `version` for edit conflicts; FKs to `entities`, `campaigns` cascade |

### rumours (`internal/plugins/rumours/migrations/`)

| Table | Purpose |
|-------|---------|
| `page_rumours` | What the party has heard about a page: `quote`, `source` (who said it), `sure` 1 to 3, `truth` (`open`/`true`/`false`, the Director's alone and never selected for anyone else), `belief` (`''`/`true`/`false`/`unsure`, what the party thinks) with `belief_by` and `belief_by_dm`, `by_dm` and `created_by` for the byline; FKs to `entities` and `campaigns` cascade. Capped at 200 per page |

### crafting (`internal/plugins/crafting/migrations/`)

| Table | Purpose |
|-------|---------|
| `crafting_settings` | One row per campaign: `skin` (`desk`/`journal`, the look players start in), `difficulty` (`easy`/`std`/`hard`), `bane` (botched work gives a bane), `skip_steps` (players may skip the steps and just roll); FK to `campaigns` cascades |
| `crafting_recipes` | A Director's recipe: `name` (unique per campaign), `template`, `bench_kind`, `result_item_id` (FK to `entities`, sets NULL) and `result_qty`, the project's `goal`, `stat`, `roll_deck` (a deck id of the campaign the project roll draws from, NULL for dice; no FK, the decks tables belong to another plugin), `prerequisite`, `source`, `cost_cents` + `cost_currency`, `who` (`all`/`learned`), and `materials`, `steps`, `colors`, `rules`, `looks`, `extras` as JSON text cleaned on every write; a material's item id is no FK, so a deleted item shows as deleted; `draft` + `draft_prompt` for an AI's draft awaiting Approve; `version` for edit conflicts; FK to `campaigns` cascades |
| `crafting_known` | Who knows a "must be learned" recipe: PK `(recipe_id, character_id)`; FKs to `crafting_recipes` and `entities` cascade |
| `crafting_material_tags` | A crafting tag on an Armory item (`metal`, `remnant_part`, `body_part`, `bone`, `hide`, `liquid`, `herb`, `magic_item`, `magic_essence`): PK `(item_id, tag)`; FKs to `entities` and `campaigns` cascade |
| `crafting_benches` | A named bench of one kind: `name` (unique per campaign), `kind`, `desk` and `journal` (each look's build-mode arrangement as JSON, NULL until arranged), `upgrades` (the pieces' ladders and the level reached, JSON, NULL for none), `version`; FK to `campaigns` cascades |
| `crafting_projects` | A hero's crafting project: `character_id` (FK to `entities`, cascades), `recipe_id` (FK to `crafting_recipes`, sets NULL), and what the recipe said when it started (`recipe_name`, `goal`, `stat`, `result_item_id` FK to `entities` sets NULL, `result_qty`); `points`, `rolls_ready` (one per respite, stacking), `status` (`active`/`made`/`cancelled`), `delivered` (whether the made item reached the pack), `took` (what starting it took, for the Director), `details` (JSON: what the item came out as, the substitutes' standing costs), `started_by`, `started_at`, `finished_at`, `version`; FK to `campaigns` cascades |
| `crafting_respites` | One row per respite logged, from the Crafting app or the Homebrew drawer: `logged_by`, `day_label` (the calendar's date then, `''` without one), `projects` (how many got a roll), `created_at`; FK to `campaigns` cascades |
| `crafting_turns` | The once-a-respite turns a hero spends outside their own projects: `character_id` (FK to `entities`, cascades), `respite_id` (the campaign's latest `crafting_respites` row then, `0` before the first; no FK, so a new respite gives every turn back), `kind` (`try` for an experiment, `help` for a hand on a project), `project_id` (the project helped, `''` for a try); primary key on all of them with `campaign_id`; FK to `campaigns` cascades |
| `crafting_rolls` | Every project roll as made: `project_id` (FK to `crafting_projects`, cascades), `rolled_by`, `dice` (as they fell), `terms` (JSON, each term added), `total`, `points_from`, `points_to`, `work` (how the steps went, `''` for older rolls); FK to `campaigns` cascades |
| `crafting_drops` | A page's drop list, what it leaves when defeated, harvested or found: PK `(campaign_id, page_id)` (FK to `entities`, cascades), `also_page_id` (a page whose list drops first, one step; FK to `entities`, sets NULL), `drop_lines` (JSON, cleaned on every write: item, `take` with a quantity or `harvest` with a characteristic and three tier yields, and for a study its difficulty, skills, a line per result and retry rule), `updated_by`, `updated_at`, `version`; FK to `campaigns` cascades |
| `crafting_spoils` | One thing that dropped into the party's spoils tray: `page_id` (FK to `entities`, sets NULL) and `page_name` as it was, `copy_no` of `copies` (copies of one creature that dropped together), `origin` (the fight's name, `''` when put in by hand), `created_by`, `created_at`; FK to `campaigns` cascades |
| `crafting_spoil_lines` | A spoil's lines, copied from the drop list when it dropped: `spoil_id` (FK to `crafting_spoils`, cascades), `item_id` (FK to `entities`, cascades) and `item_name`, `mode`, `qty`, `stat`, `yield_low`/`yield_mid`/`yield_high`, `study` (it needs a study before a player can take it), `study_stat`, `study_once` (the first miss loses it), `study_difficulty`, `study_skills` and `study_says` (JSON), `study_retry` (`''` after a respite, `say` when the Director allows), `carried_by` (the hero whose pack holds the item of a `carried` line; FK to `entities`, cascades), `status` (`waiting`/`taken`/`cleared`/`lost`), and once taken or lost `character_id` (FK to `entities`, sets NULL), `taken_by`, `taken_qty`, `rolled` (a harvest's or the losing study's total), `taken_at`; FK to `campaigns` cascades |
| `crafting_known_items` | An item the party has identified, PK (`campaign_id`, `item_id`): `character_id` (who studied it, NULL when the Director revealed it; FK to `entities`, sets NULL), `recipes` (that study also showed the recipes that use it), `learned_by`, `learned_at`; FKs to `campaigns` and the item cascade |
| `crafting_studies` | Every study and reveal: `item_id`, `line_id` (FK to `crafting_spoil_lines`, sets NULL), `character_id` (sets NULL), `outcome` (`miss`/`known`/`lost`/`revealed`, `''` while its dice are being rolled), `rolled`, `result_key` and `result_line` (the judge's result and the line the player read), `cleared` (the Director allowed another try), `respite_id` (the latest `crafting_respites` id when it was made, so a hero studies an item once per respite), `created_by`, `created_at`; FKs to `campaigns` and the item cascade |
| `campaign_rolls` | The roll log behind the Table tab: `origin` (`chronicle`/`foundry`) and `origin_id` (Foundry's chat message id; unique per campaign and origin, so a replay is a no-op), `source` (`table`/`crafting`/`foundry`), `roller_id` (no FK) and `roller_name`, `label`, `formula`, `dice` (JSON, as they fell), `modifier`, `total`, `outcome`, `why`, `from_where`, `mode` (`public`/`gm`/`blind`/`self`, who may see it), `roller_dice` (JSON: the 3D dice every screen throws the roll in, settled when it was made; `''` on older rolls), `character_id` (the hero a Table roll was made for, NULL for none and for older rolls; no FK; never selected for the log), `bent_at` (NULL until a fate card bends the roll; the conditional-update claim that keeps it to one bend), `bent_note` (the public line the bend leaves) and `bent_before` (JSON: the roll as it fell) and `bent_by_copy` (the deck copy that bent it); FK to `campaigns` cascades |
| `campaign_roll_settings` | The campaign's dice: the table's look (`quick`/`rune`/`none`, which a new player starts on), the 3D set, colour, crit success, crit fail, detail, the sets on offer to players and whether players may pick their own (empty name = the default); FK to `campaigns` cascades |
| `campaign_roll_member_dice` | One member's own dice in one campaign, PK (`campaign_id`, `user_id`): `dice_set`, `dice_colour`, `crit_succ`, `crit_fail` (empty = the campaign's). Honoured only while the campaign lets players pick and the set is on offer; a pick that no longer counts is skipped, never deleted; FKs to `campaigns` and `users` cascade |

### fieldrules (`internal/plugins/fieldrules/migrations/`)

| Table | Purpose |
|-------|---------|
| `field_rules` | A campaign's worked-out rules: `name` (unique per campaign), `follows` (a field key, `moon:<name>`, `tracker:<name>` or `time of day`), `rows_json` (rows of `is` or `from`/`to`, optional `eventTag`/`time` conditions, with `gives`, read and written whole), `adjust_json` (NULL or the steps that change a numeric result by a page tracker); FK to `campaigns` cascades |
| `local_words` | What one place or era calls a word: `word`, `local_word`, `place_id` (FK to `entities`, cascades) or `era_id` (no FK; eras are the calendar's), `scope_key` (`p:<page id>`/`e:<era id>`) for the one-per-place-or-era unique key, `dm_only`; FK to `campaigns` cascades |

### trackers (`internal/plugins/trackers/migrations/`)

| Table | Purpose |
|-------|---------|
| `tracker_kinds` | A campaign's saved kinds of tracker: `name` (unique per campaign), `shape` (`count`/`steps`/`clock`), `min_value`/`max_value` (a clock's segments are `max_value`), `steps` and `bands` as JSON text, default `visibility` (`directors`/`everyone`; a tracker's own may also be `players`), optional `every_type_id` (the kind appears on every page of that category without being placed), `version` for edit conflicts, optional `owner` (unique per campaign: the record another plugin keeps the kind in step with, `homebrew:<recipe>:<kind>:<part key>` for a Homebrew Workshop part; NULL for a hand-made kind); FK to `campaigns` cascades. At most 200 per campaign |
| `trackers` | A kind placed on one page: `name` (unique per page), `visibility`, `sort_order`; FKs to `entities`, `campaigns` and `tracker_kinds` cascade (the last so a campaign delete never depends on row order; the service refuses to delete a kind in use, in one statement). At most 40 per page |
| `tracker_entries` | The ledger. One line per change: `op` (`add`/`set`), `amount`, `note` (Directors, and the player who wrote the line), `source`, the in-game date it was logged on (`game_year`/`game_month`/`game_day`/`game_label`, null without a calendar), `struck_at`/`struck_by` (a struck line stays but no longer counts). A tracker's value is the fold of its unstruck lines, clamped per line. FK to `trackers` cascades. At most 10,000 per tracker |
| `tracker_players` | The players chosen to see a tracker whose `visibility` is `players`: `PRIMARY KEY (tracker_id, user_id)`, `can_change` (may log add and set lines, nothing more), `created_at` (the grant counts only if not before the member's `joined_at`); FKs to `trackers`, `campaigns` and `users` cascade. Read only while the tracker is `players`; the service clears a tracker's rows when it leaves `players` |

### homebrew (`internal/plugins/homebrew/migrations/`)

| Table | Purpose |
|-------|---------|
| `homebrew_recipes` | Homebrew Workshop recipes: `name` (unique per campaign), `doc` (JSON: parts, When/Then rules and the canvas `layout`, validated by the service and by each part's owning plugin), `version` for edit conflicts, `created_by`; FK to `campaigns` cascades. At most 200 per campaign |
| `homebrew_test_tries` | Where a hero stands with a "The player makes a test" step's retry rule: one row per `campaign_id`, `recipe_id`, `step_key` (a hash of the step's characteristic, difficulty and skills) and `hero_key` (the hero's page id, else `u:<user>`), with `tried_at` and `allowed` (the Director allowed another go; a new try clears it). FK to `campaigns` cascades |
| `homebrew_runs` | Each time a recipe's rule started: `recipe_id` and `recipe_name` as they were, `what` (a plain line, 200 characters), `rule_json` (the rule as it was), `scope` (the page it fired on, or NULL), `payload` (what fired it), `status` (`done`/`failed`/`stopped`/`held`/`running`/`dismissed`/`declined`/`replied`/`withdrawn`/`missed`), `outcome` (JSON list of lines), `created_by`/`created_at`, `done_by`/`done_at`, `ask_at` (the "Ask the Director" or "The player rolls first" step a run waits or waited at, from 0; NULL when it never stopped), `answer` (JSON `{kind, reply, changes, roll, test, told}`; `roll` is the player's roll `{label, formula, target, total, made, rollId}`, `test` a judged test's result and retry reference, `told` the words a test's steps said to the hero), `wait_for` (the player a held run waits on for their roll; NULL while it waits on a Director). Indexed by campaign, status and time, by campaign, `created_by` and time for a person's own asks, and by campaign, `wait_for` and time for the rolls waiting on them; FK to `campaigns` cascades. The newest 200 finished runs per campaign are kept; held runs are never pruned. Undo (migration `005_homebrew_run_undo`): `undo_json` (per undoable step `{step, action, data}`; NULL when none or once undone), `undone_at`/`undone_by` (claimed once by a conditional update); indexed by campaign, `scope` and time for a hero's recent changes |

### encounters (`internal/plugins/encounters/migrations/`)

| Table | Purpose |
|-------|---------|
| `encounters` | Fights a DM plans on a page: `entity_id` is the page, `name` and `ready` are columns for Foundry's sorted, searchable list, `data` is the JSON of hero page ids and creature rows (`entityId`, `name`, `count`, `group` A to H, `start` seen/hidden/later), `version` for edit conflicts; FKs to `entities`, `campaigns` cascade |
| `encounter_runs` | The fight running on the DM Screen's Fight section, one per campaign (`campaign_id` is the key): `data` is the JSON copy of the encounter's lines with initiative, hit point boxes and conditions, `version` for edit conflicts; no key to `encounters` (a fight in progress outlives its encounter); FK to `campaigns` cascades |
| `encounter_party_pools` | What the heroes' pool (hero tokens) stood at when the last fight was last played, one row per campaign: `label`, `amount`, `played_at`; the next fight within 12 hours opens with it; FK to `campaigns` cascades |

### armory (`internal/plugins/armory/migrations/`)

| Table | Purpose | Notable columns |
|---|---|---|
| `armory_item_shares` | Remembers which view grants on a hidden item came from a holder sharing it with the party, so un-sharing takes back only what sharing added | `PRIMARY KEY (character_id, item_entity_id, user_id)`; `made_grant` = the share added the grant; FKs to `campaigns` and `entities` (`ON DELETE CASCADE`) |
| `armory_item_looks` | A page's look, usually an item's: how it glows, sounds and strikes (the Look block); `madeFrom` inside names the page whose look it carries | PK `item_entity_id` FK→`entities` CASCADE; `look` TEXT (a normalized JSON document of fixed-list values, including looks placed on stage spots); `updated_by` |
| `armory_item_copies` | Part of a holder's count of an item that remembers marks, a quality, a quirk, its maker or harvester, and when it goes off; the rest of the count is plain | PK `id`; `holder_kind` `character`/`stash` + `holder_id` (not FKs: two tables); `quantity`; `memory` TEXT (JSON the service cleans); FKs to `campaigns` and `entities` (`ON DELETE CASCADE`) |
| `armory_move_picks` | The copy a waiting move request asked for, so it is still the one that goes when approved | PK `move_id` FK→`item_moves` CASCADE; `copy_id` FK→`armory_item_copies` CASCADE |
| `armory_item_places` | Which container a hero carries an item in (`hand`, `worn`, `belt`); no row is the backpack | PK (`character_id`, `item_entity_id`); `place`; FKs to `campaigns` and `entities` (`ON DELETE CASCADE`) |
| `armory_campaign_prices` | What a day's food costs in the campaign's main coin; every everyday price in Fill the shelves follows it. No row reads as 1 | PK `campaign_id`; `food_price` DECIMAL(10,2); `updated_by` |
| `shop_good_secrets` | The owner's hidden note and extra on a shop listing; players read them only through a counter-roll reveal | PK (`campaign_id`, `shop_entity_id`, `relation_id`); `note`, `extra` VARCHAR(400); FKs to `campaigns`, `entities`, `entity_relations` (`ON DELETE CASCADE`) |
| `shop_counter_rolls` | A character's haggle or look closer on a listing for one shelf day; the unique key is the one-try-a-day rule | PK `id`; UNIQUE (`campaign_id`, `shop_entity_id`, `relation_id`, `character_id`, `action`, `shelf_day`); `tier`, `pct` (haggle price change), `roll_total`; FKs to `campaigns`, `entities` (shop, character), `entity_relations` (`ON DELETE CASCADE`) |

### rolltables (`internal/plugins/rolltables/migrations/`)

| Table | Purpose | Notable columns |
|---|---|---|
| `campaign_roll_tables` | One JSON document per campaign holding all its rolling tables, replaced as a unit. A table may carry `visibility` (`everyone` or `dm_only`, who sees a calendar day's roll), and a line may carry `when` (the day conditions the client engine reads; the service validates them) | `campaign_id` PK, FK→`campaigns` CASCADE; `data` LONGTEXT; `updated_by` |

### designs (`internal/plugins/designs/migrations/`)

| Table | Purpose | Notable columns |
|---|---|---|
| `design_library` | A campaign's saved designs (room themes now, crafting designs later); a copy taken from a code or another campaign is its own row | PK `id`; `campaign_id` FK→`campaigns` CASCADE, index (`campaign_id`, `kind`); `kind`; `system_id` copied from the campaign when saved; `name` (60), `note` (140); `maker_user_id` (no FK, so a design outlives its maker) and `maker_name`; `data` LONGTEXT JSON; `origin` `made`/`code`/`shared`, `origin_ref` text label (the maker's display name; never a campaign name) |
| `design_shares` | The link for a shared design | PK `design_id` FK→`design_library` CASCADE; `link_token` UNIQUE, NULL while off; `link_on` |
| `design_share_owners` | Owners a design is named to | PK (`design_id`, `user_id`); FKs to `design_library` and `users` (`ON DELETE CASCADE`) |
| `design_gallery` | The server gallery: a snapshot copy of a library design published for every Owner on the instance | PK `id`; UNIQUE (`publisher_user_id`, `source_design_id`) so a library design is published once; no FK on either (an entry outlives its library design and its account); `kind`, `system_id`, `name` (60), `note` (140), `maker_name` (100), `data`, `data_hash` (sha256 of kind + canonical data, for the duplicate rule); `status` `visible`/`pending`/`rejected`/`removed`; `reasons` JSON array of codes; `reviewed_by`, `reviewed_at` |
| `design_gallery_reports` | One Owner's report of an entry | PK (`entry_id`, `reporter_user_id`); `reason` `adult`/`spam`/`other`, `note` (140); FK→`design_gallery` CASCADE |
| `design_gallery_events` | Every publish or update attempt, for the 24-hour rate rule; kept apart so unpublishing never resets the count | PK `id`; index (`user_id`, `created_at`); rows older than two days are pruned on write |

### ai_workspace (`internal/plugins/ai_workspace/migrations/`)

| Table | Purpose | Notable columns |
|---|---|---|
| `ai_import_parts` | Pasted parts of a multi-paste AI answer, held in the tray until the whole answer is in | PK `(campaign_id, answer_key, part_no)`; `part_of`, `needs`; `markdown` MEDIUMTEXT (cleared once `applied_at` is set); FK→`campaigns` CASCADE |
| `ai_import_blocks` | SHA-256 of every applied block, so a repeat paste is flagged; the text is never kept | PK `(campaign_id, block_hash)` |
| `ai_note_access` | Which shared Journal entries and jots the AI may change besides the owner's | PK `campaign_id`; `co_dms`, `scribes`; no row = both off |

### pagetests (`internal/plugins/pagetests/migrations/`)

| Table | Purpose | Notable columns |
|---|---|---|
| `page_tests` | A long effort the party makes on a page (a montage, a chase) and its result | `name`, `shown` columns (listed by name; players get shown tests only); `data` LONGTEXT JSON validated in the service; `version` for edit conflicts; FK→`entities` and `campaigns` CASCADE |

### questions (`internal/plugins/questions/migrations/`)

| Table | Purpose | Notable columns |
|---|---|---|
| `page_questions` | An open question on a page: the test, true layers, wrong answers, angles, what was learned and the tries | `name`, `shown` columns (players get shown questions only); `data` LONGTEXT JSON validated in the service; `version` for edit conflicts; FK→`entities` and `campaigns` CASCADE |

### ai_connector (`internal/plugins/ai_workspace/connector/migrations/`)

| Table | Purpose | Notable columns |
|---|---|---|
| `ai_connections` | One key a person made so an AI app can read the campaign and ask for changes; one live key per person per campaign | `key_hash` CHAR(64) UNIQUE (SHA-256; the key itself is never stored); `key_hint` (last 4); `privacy` (`safe` or `permitted`, the owner may change it); `can_ask` (the Change setting; FALSE is Only look); `expires_at`, `revoked_at`, `last_used_at`; `paused_at` (set while the owner or site admin has paused the key); `client_name`; `seen_apps` (every app name the key connected as, comma-separated, 255 chars); `for_player` (set when the key is made by someone other than the owner; it then acts as that player, and its rights never change with the maker's role); FK→`campaigns` CASCADE |
| `ai_connection_calls` | "What it did": one row per tool call, never the answer | `(campaign_id, id)` index; `tool`, `summary`, `note`, `ok`; FK→`ai_connections` CASCADE; 500 kept per person per campaign |
| `ai_connection_requests` | What an AI asked for, waiting for the review of the person whose key it came with; nothing in it is applied until they press Apply | `(campaign_id, status, id)` index; `body` MEDIUMTEXT (the blocks, paste format, at most 256 KB); `summary` (the AI's line), `counts`, `blocks`, `app_name`; `status` (`waiting`, `answered`, `turned_down`), `outcome`, `decided_at`, `undone_at` (set by one conditional update when the owner presses Undo, so a double press runs once); FK→`campaigns` CASCADE; 20 waiting at most, 100 answered kept, per person per campaign |
| `ai_request_befores` | What an applied request changed that Undo can put back: one row per page title and text, home page or tracker's settings | `request_id` FK→`ai_connection_requests` CASCADE (pruning a request takes its rows), `campaign_id` FK→`campaigns` CASCADE; `kind` (`page` or a record kind), `target_id`, `target_name`, `action`; `before_json` MEDIUMTEXT NULL (the thing as it was; NULL when it did not exist or sits in the Trash; may hold GM-only text, never sent to a page); `after_hash` (fingerprint of what the request left, which Undo compares with the live state); `keep_until` (30 days; an hourly purge deletes past it), `undone_at`, `undone_by` |
| `ai_connection_alerts` | Warnings about AI keys for the owner and site admin: a new app, repeated limit hits, a flood of wrong keys | `kind` (`new_app`, `limit`, `wrong_keys`); `campaign_id` and `connection_id` NULL for a flood (FK CASCADE otherwise); `address`, `detail`, `hits`; `settled_at`, `settled_how` (`mine`, `paused`, `ended`, `lifted`, `seen`); open warnings indexed |
| `ai_brought_pictures` | Pictures a connected AI brought in (by link or drop link) that no page has kept yet; the picture itself is a `media_files` row | `media_id` PK (no FK: the media row may be trashed or purged on its own), `campaign_id` FK→`campaigns` CASCADE, `connection_id`, `source` (the site's name, or `drop`), `created_at` indexed; a row goes when a page uses the picture, when it is put in the Trash after its request was turned down, or a day after it came in when no request named it; not in save points |
| `ai_campaign_access` | The owner's "Stop all AI here" | `campaign_id` PK FK→`campaigns` CASCADE; `cut_off_at` (NULL = AI allowed); `players_allowed` (the owner lets players use their own AI) |
| `ai_server_access` | The site admin's AI switches, one row (`id` = 1) | `ai_off`; `players_allowed` (FALSE blocks players' AI in every campaign); `updated_by` |

### player_changes (`internal/plugins/playerchanges/migrations/`)

| Table | Purpose | Notable columns |
|---|---|---|
| `player_changes` | The last month of what Players changed on pages (a sheet field, a page's name or text, a page removed), for the owner's "What players changed" | `kind` (`field`, `text`, `removed`); `old_text`/`new_text` as shown (2000 chars), `old_json`/`new_json` as stored, for Undo (dropped past 64 KB; a page text keeps its whole plain text there to work out the words); `source` (`web`, `ai`), `app`; `undone_at`/`undone_by`; `entity_id`, `user_id` carry no FK so the history outlives both; FK→`campaigns` CASCADE |
| `player_change_packs` | Older months, one gzip'd JSON array per campaign and month | PK `(campaign_id, month)`; `body` MEDIUMBLOB; `keep_until` fixed when packed from the Long-term trash length, so shortening it never removes anything early; FK→`campaigns` CASCADE |
| `player_change_kept_pages` | Pages a player removed that the campaign Trash keeps past its days (Long-term trash) | PK `(campaign_id, entity_id)`; `keep_until`; FK→`campaigns` CASCADE |
| `player_change_seen` | When each owner last opened "What players changed", so Needs you counts only what changed since (the last week if never) | PK `(campaign_id, user_id)`; `seen_at` DATETIME(6), only ever moved forward; not in save points; FK→`campaigns` CASCADE |

### transformations (`internal/plugins/transformations/migrations/`)

| Table | Purpose | Notable columns |
|---|---|---|
| `hero_layers` | A layer on a hero's page (a vampire's bite, rising as a revenant) that changes sheet fields without writing them | `name`, `source` (the preset, such as `drawsteel:revenant`); `data` LONGTEXT JSON (`note`, `changes` of `{field, op, value, label}`) validated in the service; applied oldest first by `created_at`, ties by `seq` (auto-increment); at most 20 per page; FK→`entities` and `campaigns` CASCADE |

### decks (`internal/plugins/decks/migrations/`)

| Table | Purpose | Notable columns |
|---|---|---|
| `decks` | A deck: `name` (unique per campaign), `kind` (`hero`, `party`, `event`; only sets defaults), `holder_entity_id` (the hero page of a hero deck; cleared, not cascaded, when the page is purged), `next_card_id` and `last_card_id` (a Director's nudges to the draw, no FK: the repository clears them when a draw uses them or the card is deleted; never sent to a player), `settings` and `look` (JSON text, a re-marshal of the service's typed structs), `version` (a stale save is a conflict). FK to `campaigns` cascades. At most 60 per campaign |
| `deck_players` | The players a Director chose for a deck: PK `(deck_id, user_id)`; `draws_left` (NULL is no limit); `created_at` (a grant counts only if not before the member's `joined_at`); FKs to `decks` and `users` cascade |
| `deck_cards` | A card definition: `name` (unique per deck), `kind_key`, `words` (the face a player reads), `director_note` and `when_json` (never sent to a player), `picture` (a campaign media file id, no FK; the media server hides it while the card is face down, ADR-078), `corner`, `rare` (part of the face), `copies` (1 to 20), `fate` (`''` is the deck's default), `when_open` (derived: some test is printed), `has_when` (the list is not empty; `INDEX(campaign_id, has_when)` makes the post-save question one lookup), `said_at` ("the Director says so"; cleared when a copy leaves the pile), `fits_since` (when the tests started to hold, for rising-edge detection), `ask_first`, `effects_json` (a fate card's bend, part of the face; NULL for none: a card's number and condition effects are Homebrew rules, see `homebrew_recipes`). `when_json` is a list of up to four tests (see the decks `.ai.md`). `INDEX(campaign_id, picture)` serves the media server's per-request card-picture lookup. FKs cascade. At most 200 per deck |
| `deck_copies` | One physical card: `zone` (`pile`, `shown`, `hand`, `play`, `used`, `gone`), `holder_entity_id` (the hero page holding it; NULL in `play` is the whole table, and NULL in `hand` on a party deck is the party's own hand), `face_up`, `is_open` (a face-up card in a hand its holder has shown to the table; implies `face_up`, cleared when the copy leaves the hand), `asked_at` (an ask-first play waiting for a Director), `dealt_by`, `dealt_at`, `turned_at`, `moved_at`. The pile has no stored order. FKs to `decks`, `campaigns`, `deck_cards` and `entities` cascade. At most 600 per deck |
| `deck_moments` | One waiting notice for one deck: `card_id` (the card picked blind among those that fit), `subject_entity_id` (the hero an `any` test held for; SET NULL), `fit_count`, `reading_text`/`reading_source`/`read_at` (what the first number or tracker test said, Directors only), `state` (`waiting`, `invited`, `dealt`, `drawn`, `dismissed`, `lapsed`), `quiet`, `invited_user_id`, `open_deck_id` (the deck id while open, NULL once closed; `UNIQUE` so a deck has at most one open moment), `closed_at`, `closed_by`. The newest few closed moments per deck are kept. FKs cascade (campaign, deck, card), SET NULL for the subject and the invited user |
| `deck_log` | One line per move, Directors only: `action`, `actor_user_id`, `holder_entity_id`, `card_name` (so a line reads by card after the copy's id is refreshed), `seen` (set when a taken-back copy was face up). The service keeps the newest 1000 per deck. FKs to `decks` and `campaigns` cascade; `card_id` and `copy_id` carry no FK so a line outlives its card |

## MariaDB-specific notes

- **JSON columns:** MariaDB validates JSON on write. Prefer loading full JSON
  into Go and processing there over `JSON_EXTRACT()` queries.
- **UUIDs:** stored as `CHAR(36)`/`VARCHAR(36)`, generated in Go (`uuid.New()`
  or a hex-formatted `generateID()`).
- **Full-text search:** `FULLTEXT` indexes exist on `entities.name`,
  `entities.search_text`, `entity_aliases.alias`, and
  `bestiary_publications.(name, description)`. Query with
  `MATCH(...) AGAINST(? IN BOOLEAN MODE)`.
- **Timestamps:** `DATETIME`, not `TIMESTAMP` (2038 limit), except a handful of
  older columns. The DSN needs `parseTime=true` to scan into `time.Time`.

## Migration structure (ADR-028)

Two tiers; runners are `internal/database/plugin_schema.go` and
`internal/database/plugin_health.go` (which plugins have healthy schemas).
A schema change is always a new numbered file; rules in `.ai/conventions.md`
§Migration Safety Rules.

- **Core** (`db/migrations/`): fatal on failure, runs first.
- **Plugin** (`internal/plugins/<name>/migrations/`): a failure degrades that
  plugin only. Each plugin owns its own numbered sequence and tables, and may
  reference core tables. A cross-plugin FK must not break rank order (see the
  calendar, timeline and sessions notes above).
