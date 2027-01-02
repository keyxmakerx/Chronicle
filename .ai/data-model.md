# Data Model

One line per table: what it holds and what its fields mean where the name does
not say. The migrations are the source of truth, and the comment at the top of a
migration explains the table it makes:

- Core: `db/migrations/*.up.sql`, runs first.
- Plugins: `internal/plugins/<name>/migrations/*.up.sql`, run after core in rank
  order (`addPluginSchema` in `cmd/server/plugin_schema*.go`). A plugin with no
  `migrations/` folder uses core tables (ADR-028).

Update the line here with each migration.

## Conventions

**Names and keys**
- Tables are plural, tables and columns `snake_case`. A campaign's table carries
  `campaign_id`, usually with a cascade from `campaigns`.
- Primary key `id`: a UUID in `CHAR(36)`/`VARCHAR(36)` made in Go for what a user
  creates, `INT`/`BIGINT AUTO_INCREMENT` for joins and logs.
- Most tables have `created_at` and `updated_at`.
- `created_by`, `updated_by` and other actor columns only record who acted, mostly
  with no foreign key. The code never deletes a `users` row: a deleted account is
  emptied, disabled and named "Former member" (`users.deleted_at`), so content
  keeps its author.

**Who owns what**
- `campaign_members.role` (`owner`, `scribe`, `player`) is the campaign-wide role.
- `entities.owner_user_id` is the player who claimed a character (SET NULL). The
  older `campaign_members.character_entity_id` counts only for a member who owns
  no page. Other players see a member's character in the member list only when
  its page is visible to every player (`RedactMemberCharacters`).

**Who can see a page.** One predicate, `visibilityFilter` in
`internal/plugins/entities/repository.go`, decides for every list, search and
lookup. Owners and Co-DMs see everything. For anyone else:
- a page in a Director-only category (Adventures) is never visible, whatever the
  grants say;
- `entities.visibility = 'default'`: visible unless `is_private`;
- `entities.visibility = 'custom'`: visible only through an `entity_permissions`
  row (`view` or `edit`, to a `role`, `user`, `group` or `public`);
- a `tag_permissions` grant on a tag the page wears makes it visible as well. Tag
  grants only widen; they never hide.

`dm_only` on `tags` and `entity_relations` hides the tag or relation itself.

**Per-object rules.** `calendars`, `calendar_events`, `map_markers`,
`map_drawings`, `timelines`, `timeline_events` and `timeline_event_links` carry
`visibility` (`visibility_override` on links) and `visibility_rules`, a JSON
`{allowed_users: [], denied_users: []}`. `entity_notes.audience` is its own
five-step scale, on top of the page's visibility.

**Trash and soft state.** Most rows are deleted for good, with their parent.
These carry `deleted_at` instead: `campaigns` (site Trash), `entities` (ADR-060),
`maps` and `sessions`, and every read must leave the row out; and `media_files`,
where a picture in a campaign's Trash still opens until the purge.
`campaigns.archived_at` keeps a campaign out of active lists.

**JSON columns**
- Rich text is a TipTap document (`entry`, `content` or `body`) next to a
  sanitized `*_html` column, which is what templates render with `templ.Raw`.
- `fields_data` holds a page's sheet values and `field_overrides` its own field
  changes.
- Prefer loading JSON into Go over querying it with `JSON_EXTRACT`.

**Edit conflicts.** `version` (`entry_rev` on `entities`) goes up with each save,
so a save made from an older copy is noticed.

## Core tables

`000001_baseline` plus the numbered migrations after it, tracked in golang-migrate's
`schema_migrations`.

### Users and site

| Table | What it holds |
|---|---|
| `users` | Accounts. `password_hash` is argon2id. `totp_secret` is AES-256-GCM under a key derived from `SECRET_KEY`. `pending_email` and `email_verify_*` run an email change. `email_proven_at`: when the email was shown to reach its owner; NULL means never, and provider sign-in links an account by email only when it is set. `guest_campaign_id`: set while the account is a guest fenced to that one campaign, cleared when they keep the account. `last_seen_at`: written at most once a day, read by the "if you're away" hand-over. `notify_prefs`: which messages reach them (`internal/notifyprefs`). `admin_nav_pins`, `view_prefs`: their own pins and view choices |
| `user_recovery_codes` | Two-factor recovery codes, each good once. `code_hash` is SHA-256 of the code without its dash |
| `oidc_settings` | The site's one sign-in provider (`id` = 1). `client_secret_encrypted` as `totp_secret`. `last_test_*` is the admin's last test, cleared on save |
| `user_identities` | Which provider account belongs to which user, unique on (`issuer`, `subject`). While `held_at` is set (after a password reset or "sign out everywhere") the link signs nobody in |
| `password_reset_tokens` | Forgot-password links, stored hashed, valid 1 hour |
| `security_events` | Site-wide security log |
| `site_settings` | Site key and value settings |
| `smtp_settings` | Outgoing email (`id` = 1). `password_encrypted` is AES-256-GCM |
| `user_storage_limits`, `campaign_storage_limits` | Upload and storage overrides. `bypass_*` is a temporary allowance |
| `update_health` | Uses and failures of each feature the running release changed (`internal/updatehealth`), for Needs you on Site admin Home. Rows for removed entries are ignored |
| `admin_activity` | Log of changes made in the admin area. `actor_user_id` is no foreign key, so rows outlive the account |
| `addons`, `campaign_addons` | Features a campaign can switch on, and which it did. The baseline seeds `addons`, so the list exists even when a plugin's own migration fails. `config_json.setup` is the settings wizard's state (ADR-043) |
| `extensions`, `campaign_extensions`, `extension_provenance`, `extension_data` | Installed WASM extensions, where they are on, which records each made (for clean removal), and their key and value data |
| `extension_schema_versions`, `plugin_schema_versions` | Which migrations ran. Only the migration runners read them |

### Campaigns and members

| Table | What it holds |
|---|---|
| `campaigns` | `slug` is unique and stays reserved in the Trash. `settings`, `sidebar_config`, `dashboard_layout` and `owner_dashboard_layout` are JSON. `join_code` is the invite link. `purge_started_at` is set when the final delete begins; Undo is refused after it |
| `campaign_members` | Who is in a campaign, with `role`. `nav_pins`: their own sidebar pins. `home_seen_at`: when they pressed "Mark as seen" on the home; only that button writes it, and NULL reads as the join time |
| `campaign_guest_codes` | One-use codes, valid 7 days, stored hashed and shown once. With `visit_days` set the code is a look-around pass: the person reads as a visitor until `visit_until` and never becomes a member |
| `campaign_invites` | Email invitations, `player` or `scribe` |
| `ownership_transfers` | A pending hand-over, one per campaign, valid 72 hours |
| `campaign_groups`, `campaign_group_members` | Named groups. A permission can be given to one |
| `campaign_player_groups` | Named lists of players a Director offers things to. They grant no access. `user_ids` is JSON with no foreign key, so someone who left is skipped. At most 30 per campaign |
| `customize_drafts` | An owner's unsaved Customize work, one JSON object, at most 1 MiB |
| `campaign_member_look_picks` | A member's own look for one part (`sheet`, `dmscreen`). Used only while the campaign lets them choose |
| `trash_batches` | One admin file clean-up waiting in the site Trash. `state` (`trashed`, `restoring`, `purging`) moves by single conditional UPDATEs, so Undo and purge exclude each other |
| `audit_log` | A campaign's log of creates, updates and deletes |

### Categories and pages

| Table | What it holds |
|---|---|
| `entity_types` | A campaign's categories. `fields`, `layout_json`, `dashboard_layout`, `pinned_entity_ids` are JSON. `preset_category` names the system preset it came from. `parent_type_id` makes a sub-category. `claimable`: NULL means decide by `isClaimableType`. `new_pages_hidden`: NULL means hidden |
| `entity_type_field_switches` | The owner's answer to a game system's field switch for a category. No row means not answered. `old_fields` is what switching back restores |
| `entity_set_aside_values` | Values a field switch took off a page. Director team only, and kept out of `fields_data` so no read or whole-sheet save reaches them |
| `entities` | Pages. `parent_id` (a page) and `parent_node_id` (a sidebar folder) exclude each other. `playable`: on the Characters roster with or without an owner. `shop_good`: a page made for a shop's stock; lists, search, Auto-link, recent pages and sync leave it out unless they ask (`ListOptions.ShopGoods`), while a lookup by id finds it. `revealed_at`: when a hidden page was shown to players, for the home's "Shown to you". `trash_root_id`: the page whose deletion took this one along. `map_id` points at a plugin's table, so maps migration 005 adds its key. `search_text` is the plain text of the page and its fields |
| `entity_versions` | A page's title and text history. `kind` is `created`, `edit`, `restore` or `baseline` |
| `entity_aliases` | Other names a page is found and linked by |
| `entity_places` | Extra places a page is listed in the page tree. `entities.parent_id` stays its one real home |
| `sidebar_nodes` | Folders in the page tree. They hold no content |
| `sidebar_child_orders` | How one sidebar list is ordered when not A to Z. `container_id` is a category id as text, or a folder's or page's id (no foreign key) |
| `sidebar_pins` | Pages the Director team put at the top of their own sidebar list |
| `entity_favorites`, `saved_filters` | A person's stars and saved tag filters |
| `entity_posts` | Extra texts on a page. `is_private` is Director-only |
| `entity_notes` | One person's notes on a page. `audience`: `private`, `dm_only`, `dm_scribe`, `everyone`, or `custom` with the user ids in `shared_with` |
| `entity_permissions` | View and edit grants on a page, unique on page, subject and permission |
| `entity_relations` | A typed link between two pages, with `metadata` JSON |
| `tags`, `entity_tags` | Labels, and which page wears which. A page with no picture shows the `image_path` of its first tag that has one, in `entity_tags.sort_order` |
| `tag_permissions` | View grants a tag gives every page that wears it |
| `content_templates`, `worldbuilding_prompts` | Starting texts and writing prompts, for the site (`is_global`) or one campaign |
| `layout_presets` | Reusable page layouts, same shape as `entity_types.layout_json`. `is_builtin` ones cannot be changed or deleted |

### Notes and files

| Table | What it holds |
|---|---|
| `notes` | Journal notes and page jots. `parent_id` and `is_folder` make folders. Readers: `is_shared` (the party), `shared_with` (user ids), `shared_with_gm`. `linked_note_id` ties a jot to a Journal note (no foreign key). `locked_by` and `locked_at` are the edit lock. `content` is an old block list beside `entry` |
| `note_versions`, `note_attachments` | A note's saved versions; its audio files with transcripts |
| `note_pictures` | Which notes hold which note pictures. A note picture opens only for someone who can read a note listed here |
| `notes_app_grants` | A player's grant for an outside app, such as the Foundry notebook, to use their notes in one campaign. Stores the token's SHA-256 |
| `media_files` | Uploads. `content_hash` avoids storing the same file twice in a campaign. `trash_batch_id` and `deleted_at` mark a file in a Trash; it stays on disk until the purge |
| `page_files` | Which page a file is attached to. `gm_only` files open for the Director team only |

### Shops, stashes and items

The armory plugin's rules are in `internal/plugins/armory/.ai.md`.

| Table | What it holds |
|---|---|
| `shop_transactions` | Purchases, sales, transfers, gifts and restocks. `price_paid` is the shown text, `price_numeric` the number |
| `inventory_instances`, `inventory_items` | Named item collections, and what is in them |
| `shop_rooms` | One walk-in room layout per shop, as JSON. The goods stay in `entity_relations` |
| `shop_purchase_requests` | A basket waiting for the Director. `quoted_total` is the price the player saw |
| `stashes`, `stash_viewers`, `stash_items` | A hoard outside any character, which characters may see it, and what is in it. `money` cannot go below 0 |
| `item_moves` | Every item or money move, and requests waiting for the Director (`pending`) |
| `campaign_downtime` | Whether players may move and buy without asking. No row means closed |

### Game system content a campaign adds or changes

Keyed by campaign and `system_id`; `field_key` is the pick list.

| Table | What it holds |
|---|---|
| `campaign_book_chapters`, `campaign_book_pages` | A campaign's own chapters and edited pages in a system's Rulebook. `director` marks a Director-only chapter. `package_index` is the package page a row replaces, NULL for an added page. `base_hash` shows when the package page changed since it was copied |
| `campaign_system_entries` | A campaign's own pick-list entries. `visibility` is `everyone`, `directors`, or `character` (kept to `for_entity_id`). A player's entry stays `draft` or `sent`, seen by its writer and Directors, until one accepts it. `stands_for` is the standard entry it replaces, at most one stand-in each |
| `campaign_system_left_out` | Standard entries the campaign does not offer. Their names still answer with the Director's `sentence` |
| `campaign_system_entry_names` | Old names of renamed entries, which heroes and links still resolve through |
| `campaign_system_entry_notes` | What a Director told the players about a change to an entry |
| `campaign_entry_grants` | Permission for one player to write one entry. `budget` is its points total (0 = none). `entry_id` is set once used |
| `campaign_choice_rules` | Limits on hero choices: `open`, `ask_first`, `not_offered` or `required`, for everyone (`target_user_id` = `''`) or one player. `entry_key` is a package entry's slug, a campaign entry's id (ids never repeat, slugs can), or `*` for all of that source |
| `campaign_choice_requests` | Picks waiting for a Director's yes. They are never written into the hero's own fields, which the sheet and Foundry read as real |
| `campaign_choice_pins` | Entries pinned to the top of a pick list. `entry_key` is `package:<slug>` or `campaign:<id>` |
| `campaign_card_looks` | The border an owner gave a package entry's card. No row: the system's own look. `border` = `''`: no border. A campaign's own entry keeps its border in its `card_border` property |

## Plugin tables

A failed plugin migration switches off that plugin only, so optional blocks have a
schema slug of their own. The slug is what `plugin_schema_versions` stores; it is
the folder name unless given here.

### bestiary

Creature stat blocks shared across the whole site, not one campaign.

| Table | What it holds |
|---|---|
| `bestiary_publications` | A stat block. `visibility` is `draft`, `published`, `unlisted`, `archived` or `flagged`; `prior_visibility` is what to go back to after moderation. `system_id` comes from the publishing campaign, never a fallback. `legacy_escaped_text` = 1 marks text an old write path escaped, cleared by a boot repair |
| `bestiary_ratings`, `bestiary_favorites`, `bestiary_flags` | One rating, star or report per person |
| `bestiary_imports` | Which campaign brought a stat block in, and the page it made |
| `bestiary_moderation_log` | What moderators did |

### calendar

`019_calv5_clean_slate` emptied `calendars` and `calendar_events` and cannot be
undone (`docs/deployment.md` §6). `sessions` and `timelines` hold foreign keys into
both. Behaviour: `internal/plugins/calendar/.ai.md`.

| Table | What it holds |
|---|---|
| `calendars` | A calendar: its current date, clock, leap rule, look, and the real date it is anchored to. At most one default per campaign (`default_marker`) |
| `calendar_months`, `calendar_weekdays`, `calendar_seasons` | The shape of the year. `is_intercalary` months sit outside the weeks |
| `calendar_moons` | Moons. `phase_mode` is `cycle` or `manual`. `hidden_from_players` hides one except where a reveal covers the day |
| `calendar_moon_marks` | The state a Director set for a manual moon, from that day until the next mark. Players see it when `shown` |
| `calendar_moon_reveals` | Days a hidden moon is shown to players: `days` (a range) or `event` (every day of every occurrence) |
| `calendar_eras` | Named stretches of years. `dm_note` is Director-only; `hidden_until_begins` hides an era from players until its first day |
| `calendar_cycles`, `calendar_cycle_entries`, `calendar_festivals` | Repeating year cycles, and named festival days |
| `calendar_event_kinds` | A campaign's kinds of event, with a default announcement |
| `calendar_events` | Events. `recurrence_rule` is the "repeats by rule" shape. `status` is `planned`, `happened`, `moved` or `called_off`, with `outcome` and `moved_from_*` |
| `calendar_event_overrides` | One occurrence of a repeating event skipped or moved |
| `calendar_event_rolls`, `calendar_event_roll_nights` | What an event rolls when it happens, and one stored result per date. `locked` stops a re-roll. `told` NULL follows the result's own setting |
| `calendar_weather`, `calendar_weather_days`, `calendar_place_weather_days` | The weather now, for a date, and for a date at a place with its own climate. `locked` keeps Generate from replacing a day |
| `calendar_weather_settings` | The world's climate, and the owner's own kinds of weather |
| `calendar_party_places` | Where the party is from a day until the next move. `place_id` NULL means everywhere else |
| `entity_era_links`, `entity_event_links` | Pages tied to an era or an event |
| `entity_era_versions` | What a page changes in one era. NULL means as the usual page |

### maps

| Table | What it holds |
|---|---|
| `maps` | A picture and how it opens. `display_settings` NULL means every default. There is no visibility column: a player sees only a map a Director gave to their character (`armory_map_gives`; maps `.ai.md`, "Who sees a map") |
| `map_campaign_settings` | The campaign's default frame. No row means `atlas` |
| `map_markers` | Pins, at `x` and `y` from 0 to 100 percent. `linked_map_id` opens another map of the same campaign, never its own |
| `map_layers`, `map_drawings` | Layers and what is drawn on them, pictures included |
| `map_tokens` | Tokens, with the bars, aura, light and vision Foundry uses. `is_hidden` ones are for the Director team |
| `map_fog` | Fog polygons |
| `map_hex_layers` | A map's hex layer, on while the grid type is hex. `storm_test_id` and `storm_region_id` are what a sandstorm follows |
| `map_hex_cells` | Painted hexes; an unpainted one has no row. `road`, `river` and `trail` are six-bit side masks: bit i is neighbour i in `Neighbors()` order, 0 is a dot, NULL is none |

### sessions

| Table | What it holds |
|---|---|
| `sessions` | Game nights. `scheduled_time` is in the organizer's zone (`scheduled_tz`). `recap_posted_at` is set the first time a recap is written and never moves. `calendar_event_id` is the calendar event a night was made from |
| `session_entities` | Pages tied to a night |
| `session_attendees`, `session_occurrence_rsvps` | Answers, for a single night and for each date of a repeating one |
| `session_evenings` | One per ended or noted night: the Director's `notes` (JSON: moments left out of the recap, tests not played, where the party stopped, the line for next time) and `ended_at` |
| `session_night_recaps` | The recap and picture of each date of a repeating night other than its `sessions.scheduled_date`, which uses the columns on `sessions` |
| `session_occurrence_skips` | A date taken out of a repeating night, and the night it became when it was moved |
| `session_reschedule_suggestions` | "Suggest another time" answers |
| `session_rsvp_tokens`, `slot_proposal_tokens` | Single-use links in emails, valid 7 days |
| `session_calendar_feed_tokens`, `session_calendar_feed_settings` | Each member's private feed link, and the owner's off switch (no row means on) |
| `member_availability`, `availability_exceptions` | Weekly free and busy times, and single dates. Both are wall-clock times in `tz`, never UTC, so a clock change does not shift them. `week_parity`: 0 every week, 1 or 2 alternate weeks, 11 to 15 every week but one of the month |
| `member_availability_status` | That a member has answered at all, which is different from being free |
| `slot_proposals`, `slot_proposal_options`, `slot_proposal_responses` | A Director's proposed times and the answers. Times here are UTC. Answers stay out of `session_attendees`, so campaign exports never carry them |
| `session_night_sightings` | Who the party saw. A `not_seen` row keeps a dismissed suggestion dismissed |
| `session_night_entries`, `session_night_notes`, `session_night_lines` | A member's own Journal entry for a night, notes they added to it, and short log lines. `note_id` is only a link, so the note's own sharing decides who reads it. A line's `audience` is `party`, `gm` (its writer, the Owner and co-DMs) or `me`; `character_id` and `item_entity_id` name the hero and item a line from a hero's log is about, and clear if that page is deleted |
| `session_night_presence` | Corrections to who was at a night. Presence is each member's answer for the date unless a row here (`was_there`, `set_by`) says otherwise |
| `session_night_bells` | Reminders already sent, claimed before sending so none goes twice |
| `session_event_dismissals` | Calendar events hidden with "Not this one" |
| `notifications` | The bell's messages. `read_at` NULL means unread |

### timeline

| Table | What it holds |
|---|---|
| `timelines` | A timeline, optionally on a calendar of the same campaign |
| `timeline_event_links` | A calendar event shown on a timeline, with its own label, colour and visibility |
| `timeline_events` | Events that live on the timeline only |
| `timeline_entity_groups`, `timeline_entity_group_members` | Named groups of pages |
| `timeline_event_connections` | Lines between two events. `source_type` and `target_type` are `calendar` or `standalone`; the ids have no foreign key |

### syncapi

The API for outside tools. The wire contract is `API-CONTRACT.md` in the Foundry
module's repository.

| Table | What it holds |
|---|---|
| `api_keys` | Keys for one campaign, stored hashed; `key_prefix` finds the row. `device_fingerprint` is the Foundry world the key is locked to, and `pending_device_*` the latest other world that was refused, waiting for the owner |
| `api_request_log`, `api_security_events`, `api_ip_blocklist` | Each request, each refusal, and blocked addresses (no `expires_at` means for good) |
| `sync_mappings` | Which Chronicle object is which outside one. `sync_version` finds clashes |
| `sync_changes`, `sync_change_watermarks` | The feed `GET /sync/changes` reads. `seq` is the cursor. Old rows are pruned, and the watermark tells a stale cursor to resync |
| `sync_calendar_date_beacons` | `last_served_*` is the date Chronicle last sent; `applied_*` is the date Foundry said it set. They are separate claims |
| `sync_events` | Sync history: names, ids and answers, never page text. Kept 90 days |
| `sync_attention` | Sync problems waiting for the Director. A clash keeps both versions, which can hold Director-only text, so only the Director team reads them. Kept 30 days |
| `foundry_players`, `foundry_scenes`, `foundry_scene_reports`, `foundry_monster_lists` | What Foundry last reported. Each report replaces the campaign's rows. A scene report with no scenes is different from no report |
| `foundry_monster_matches` | The Director's choice between a page and a same-named Foundry monster |

### packages

| Table | What it holds |
|---|---|
| `packages` | Game systems and Foundry modules, `type` `system` or `foundry-module`. `status` is the review state. `last_error` survives restarts |
| `package_versions` | Releases found on GitHub |
| `campaign_package_updates` | A campaign's update choice for a package: `automatic`, `pinned` (stays on `version`) or `approve_first` (`held_version` waits). No row means automatic. `admin_hold` is the site admin's own hold. For the Foundry module the mode and pin live in the campaign settings instead |

### ai_workspace (`ai_import_memory`) and its connector (`ai_connector`)

| Table | What it holds |
|---|---|
| `ai_import_parts` | Parts of a long pasted answer, until the whole is in |
| `ai_import_blocks` | SHA-256 of each applied block, so a repeat is flagged. The text is never kept |
| `ai_note_access` | Whose shared notes the AI may change besides the owner's. No row means nobody's |
| `ai_connections` | A person's key for an AI app, one live per person and campaign, stored as SHA-256. `privacy` is `safe` or `permitted`. `can_ask` lets it ask for changes. `for_player` keys act as that player for good, whatever the maker's role becomes |
| `ai_connection_calls` | "What it did": one row per call, never the answer |
| `ai_connection_requests` | Changes an AI asked for. Nothing is applied until a person presses Apply |
| `ai_request_befores` | What an applied request changed, for Undo, kept 30 days. `before_json` can hold Director-only text and is never sent to a page. `after_hash` tells Undo whether the thing changed since |
| `ai_connection_alerts` | Warnings about keys: a new app, repeated limits, wrong keys |
| `ai_brought_pictures` | Pictures an AI brought in that no page uses yet |
| `ai_campaign_access`, `ai_server_access` | The owner's and the site admin's switches. `cut_off_at` set means all AI is stopped in the campaign |

### decks

| Table | What it holds |
|---|---|
| `decks` | A deck. `next_card_id` and `last_card_id` are a Director's nudges and are never sent to a player |
| `deck_players` | Players chosen for a deck. `draws_left` NULL means no limit. A grant counts only if it is not older than the member's `joined_at` |
| `deck_cards` | Card definitions. `director_note` and `when_json` are never sent to a player, and the media server hides `picture` while the card is face down (ADR-078) |
| `deck_copies` | The physical cards. `zone` is `pile`, `shown`, `hand`, `play`, `used` or `gone`. The pile has no stored order. `holder_entity_id` NULL is the whole table in `play`, and the party's own hand in a party deck's `hand`. `shown_all` is a hand card turned over for every member. `peeked_at` is when its holder looked at it face down; it goes when the copy moves |
| `deck_rooms` | `same_room` per campaign: everyone plays in one room, so no deck offers a peek. No row is no |
| `deck_moments` | A notice that a card fits. `open_deck_id` is unique, so a deck has one open at most |
| `deck_draw_asks` | A Director asked a player to draw; the draw that answers it deletes the row. `card_id` is a card the Director chose and is never sent to the player; `offer_json` is the cards they pick one of |
| `deck_screen_picks`, `deck_fresh_seen` | Decks a Director put on the DM Screen, and dealt cards a player was already shown |
| `deck_log` | Every move, for Directors only |

### crafting

| Table | What it holds |
|---|---|
| `crafting_settings` | One row per campaign |
| `crafting_recipes` | Recipes. Materials, steps, colours, rules, looks and extras are JSON cleaned on every write. A material's item has no foreign key, so a deleted item shows as deleted. `roll_deck` NULL means dice. `draft` marks an AI's draft awaiting Approve |
| `crafting_known` | Who knows a "must be learned" recipe |
| `crafting_material_tags`, `crafting_kind_pictures`, `crafting_material_pictures` | What a material is, and the picture of a kind or of one item |
| `crafting_benches` | Named benches, each look's arrangement, and upgrades |
| `crafting_projects`, `crafting_rolls` | A hero's projects, with a copy of what the recipe said at the start, and every roll. `delivered`: the made item reached the pack |
| `crafting_respites`, `crafting_turns` | Respites logged, and what a hero already spent since the last one |
| `crafting_drops` | What a page leaves when defeated, harvested or found |
| `crafting_spoils`, `crafting_spoil_lines` | The party's tray. Lines are copied from the drop list, so a later edit does not change them |
| `crafting_known_items`, `crafting_studies` | Items the party identified, and every study |
| `crafting_packs` | Recipe packs. `body` never holds a page's text or an id. `shared` lets any Director on the site bring it in |

### rolls and rolltables

| Table | What it holds |
|---|---|
| `campaign_rolls` | The roll log. `mode` (`public`, `gm`, `blind`, `self`) decides who sees a roll. (`origin`, `origin_id`) is unique per campaign, so a replay from Foundry adds nothing. `bent_*` records the one fate card that may change a roll |
| `campaign_roll_settings`, `campaign_roll_member_dice` | The campaign's dice, and a member's own. A pick that no longer counts is skipped, not deleted |
| `campaign_roll_tables` | All of a campaign's rolling tables as one JSON document, replaced as a unit |

### armory

What each means is in `internal/plugins/armory/.ai.md`, "Tables":
`armory_item_shares`, `armory_item_looks`, `armory_item_copies`, `armory_move_picks`,
`armory_item_places`, `armory_map_gives`, `armory_hero_notes`, `armory_shop_fronts`,
`armory_shop_streets`, `armory_shop_shelves`, `armory_campaign_prices`,
`shop_good_secrets` (the owner's hidden note on a listing) and `shop_counter_rolls`
(its unique key is the one-try-a-day rule).

### dmscreen and encounters

| Table | What it holds |
|---|---|
| `dm_screen_board_items` | Pages and notes pinned in Adventures |
| `dm_screen_prefs` | Each person's saved layouts, for the DM Screen (`dm`) and the players' (`player`) |
| `dm_screen_level_up_nights`, `dm_screen_level_ups` | A level-up night and one row per hero. They never write a hero's sheet. `from_level` 0 means the sheet had no level |
| `encounters` | Fights planned on a page. `name` and `ready` are columns because Foundry sorts and searches them |
| `encounter_runs` | The fight being played, one per campaign. It copies the encounter, so it outlives it |
| `encounter_party_pools` | What the heroes' pool stood at after the last fight |
| `encounter_shown` | What was shown to players. Rows for one player carry `to_user`; labels are copies, so a renamed page does not change them |
| `fight_records` | Fights that were played. (`origin`, `origin_key`) is unique per campaign, so a replayed save updates its row |

### entities, in nine schemas

| Schema slug | Tables |
|---|---|
| `entity_standing` | `entity_standings`: how a page feels about the party (`subject_key` = `''`) or one character (its page id), `level` 0 Hostile to 4 Trusted. `entity_standing_reasons`: why, with `dm_only`, at most 300 each. `entity_standing_settings`: whether players see it; no row means yes |
| `entity_practice` | `practice_heroes`: a player's practice heroes, at most 3 each. They are not pages on purpose. `ask_status` is `''`, `waiting` or `declined` |
| `entity_companions` | `entity_companions`: a companion page tied to one hero. Its page follows the hero's owner with `playable` = 0, so it is never listed as a second hero |
| `page_layouts` | `entity_type_page_layouts`: a category's extra named layouts. `entity_page_layouts`: the one a page chose; no row means it follows its category |
| `page_pins` | `page_pins`: pages pinned for everyone on the campaign home, at most 12 |
| `hero_changes` | `hero_change_state`: when a hero last levelled up, and a Director's exception until `reopened_until` |
| `sheet_changes` | `sheet_change_requests`: a number a player changed in Foundry that waits for a Director. The sheet keeps the old value until then |
| `hero_levelup_lease` | `hero_levelup_lease`: which side, Chronicle or Foundry, is levelling a hero up. It lapses at `expires_at` |
| `sheet_history` | `sheet_field_changes`: what each save changed on a sheet. `sheet_history_access`: who besides the Director team may read it |

### history and player_changes

| Table | What it holds |
|---|---|
| `campaign_save_points`, `campaign_save_point_parts` | Copies of a whole campaign, gzipped and split so no write passes the server's packet limit. `kind`: `yours` are kept until deleted, `before_going_back` and `game_night` only the newest few |
| `campaign_save_point_occasions` | Game nights that already have a save point |
| `campaign_rewinds` | Each time a campaign went back, and the copy made just before |
| `campaign_history_access` | Members besides the Director team who may open the history, until `until` |
| `player_changes`, `player_change_packs` | What players changed in the last month, then older months packed. `keep_until` is fixed when packed, so a shorter setting never removes anything early |
| `player_change_kept_pages` | Pages a player removed that the Trash keeps longer |
| `player_change_seen` | When each owner last looked |

### Other plugins

| Plugin | Tables |
|---|---|
| cutscenes | `cutscenes`; `cutscene_showings` keeps the whole scene as shown, so viewers can watch it again after an edit; `cutscene_showing_viewers`; `cutscene_moment_answers`, one per viewer and moment |
| worldturn | `world_turn_factions`, `world_turn_moves`, `world_turns` and `world_turn_steps` are the Director's; `world_turn_news` is the only one players' reads touch |
| mysteries | `mysteries`, `mystery_answers` and `mystery_ways` are the Director's; `mystery_told` holds the lines players read, beside `mysteries.heading` |
| herothreads | `hero_threads` holds the hero's player's words beside the Directors' plan and last day it came up; `hero_thread_follows` is the Directors' |
| waiting | `waiting_state` is what each person was told or put off about one line, `waiting_rings` the rings already sent, `waiting_started` when a campaign was first looked at. The lines themselves are never stored |
| designs | `design_library`: saved looks; `design_shares` (link) and `design_share_owners`; `design_gallery`: a published copy that outlives its design and account, with `status` `visible`, `pending`, `rejected` or `removed`; `design_gallery_reports`; `design_gallery_events`, for the daily limit |
| fieldrules | `field_rules`: worked-out rules for a sheet; `local_words`: what a place or an era calls a word |
| foundry_vtt | `foundry_vtt_campaign_tokens`: raising `token_version` ends older install links |
| homebrew | `homebrew_recipes`; `homebrew_runs`: each time a rule fired, `held` while it waits for a Director or a player (`wait_for`), with `undo_json`. The newest 200 finished runs are kept and held ones are never pruned; `homebrew_test_tries`: a hero's tries at a test; `homebrew_occasions`: the days and fights each rule already ran for |
| pageblocks | `page_block_content`: one JSON document per page and block |
| pagetests, questions | `page_tests` and `page_questions`: `shown` is a column because players are listed only the shown ones |
| quests | `quests`: one JSON sheet per page; `quest_board_pages` and `quest_board_type_looks`: looks; `quest_boards`: on a page or a category, exactly one, with `who` (`dm`, `scribe`, `all`); `quest_board_items`: pins |
| rumours | `page_rumours`: `truth` is the Director's and is never selected for anyone else; `belief` is what the party thinks |
| systemstate | `entity_system_state` and `campaign_system_state`: documents a game system's widget keeps. `gm_data` is for the Director team; `public_data` for anyone who sees the page |
| tablelimits | `table_limits`: a member's own limits, one row per topic that isn't Fine, gone with the membership. No time is stored and nothing reads another member's rows with their user id; `table_pauses`: one row while a pause waits, without who asked. Save points leave both alone |
| trackers | `tracker_kinds`; `trackers` on a page; `tracker_entries`: the log, whose unstruck lines add up to the value; `tracker_players`: who sees a tracker set to `players` |
| transformations | `hero_layers`: changes laid over a sheet without writing it, oldest first, ties by `seq`, at most 20 a page |
| widgetbindings | `widget_bindings`: which data a widget on a page shows. No foreign keys on purpose, since a host or instance can be of any kind; the binding service checks them |

## MariaDB notes

- Full-text search covers `entities.name`, `entities.search_text`,
  `entity_aliases.alias` and `bestiary_publications` (`name`, `description`), with
  `MATCH(...) AGAINST(? IN BOOLEAN MODE)`.
- Use `DATETIME`, since `TIMESTAMP` ends in 2038. Some tables still have
  `TIMESTAMP` columns.
- The DSN needs `parseTime=true` to scan into `time.Time`.

## Migrations

How they run, fail and resume: `internal/database/.ai.md`. The rules for writing
one: `.ai/conventions.md`, "Migration Safety Rules".

- A failed core migration stops the boot. A failed plugin migration switches off
  that plugin.
- A plugin may reference core tables. A foreign key to another plugin's table needs
  a higher rank than that plugin's.
