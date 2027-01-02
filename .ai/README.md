# AI Documentation Index

Start at the root `CLAUDE.md`; its "Where things live" says where work is tracked
and when to edit a doc. Read a plugin's or widget's own `.ai.md` before you
change it. Older cross-repo rulings are in the frozen Cordinator repo's
`decisions/`, which code comments still cite.

## Reference files

| File | Read it when |
|------|----------------|
| `architecture.md` | You need the big picture: tiers, core packages, how a request flows |
| `conventions.md` | Before any code: patterns, who may do what, auth surfaces, migration rules, comments, CI guards |
| `ui-standard.md` | Before any visible change: what is on a page, opening and closing, motion, look, sign-off |
| `signoff-cards.md` | Before you ask the operator anything: the one format for a card on the Sign-offs page |
| `data-model.md` | You touch the database: every table, and what its odd columns and JSON mean |
| `decisions.md` | You wonder why. Append-only; code cites ADR numbers, so never renumber |
| `tech-stack.md` | You need a library, its version or where it is pinned |
| `api-routes.md` | You need a route: where they are listed and how to find the handler |
| `glossary.md` | A word is unclear |
| `troubleshooting.md` | Something fails in a way that makes no sense |
| `plugin-development.md` | You build a WASM extension |
| `designs/` | `2026-09-13-media-renovation.md`: what is left of the media plan (#733) |

`status.md` and `todo.md` only point to the issues.

## Per-plugin and per-widget docs

Each has an `.ai.md`: purpose, files, routes, rules, footguns.

- **Plugins** (`internal/plugins/<name>/`):
  - People and access: `auth`, `campaigns`, `addons`, `settings`, `smtp`, `audit`, `history`
  - Pages: `entities`, `pageblocks`, `media`, `fieldrules`, `playerchanges`, `designs`, `widgetbindings`
  - Play: `sessions`, `calendar`, `timeline`, `maps`, `encounters`, `cutscenes`, `dmscreen`, `decks`, `rolls`, `rolltables`, `tablelimits`, `talks`, `trackers`, `transformations`, `worldturn`, `pagetests`
  - Story and goods: `quests`, `rumours`, `mysteries`, `herothreads`, `questions`, `npcs`, `armory`, `crafting`, `bestiary`, `homebrew`, `waiting` (what must be fixed before the game)
  - Connections: `syncapi`, `foundry_vtt`, `packages`, `systemstate`, `vault_import`, `ai_workspace` (also `ai_workspace/aiexport/` and `ai_workspace/connector/`)
  - The site admin's: `admin`, `backup`, `restore`, `designlab`
- **Widgets** (`internal/widgets/<name>/`): `attributes`, `editor`,
  `entity_notes`, `mentions`, `notes`, `posts`, `relations`, `sky`, `tags`, `title`.
- **Core:** `internal/database/`, `internal/extensions/`, `internal/systems/`
  (one doc for all game systems, which are external packages), `internal/websocket/`.
- **Shared scripts** (`static/js/<name>.ai.md`): `boot`, `dice`, `hovercard`,
  `motion_rest`, `notifications`, `sheet_motion`, `shortcuts_help`,
  `sidebar_tag_filter`, `sidebar_tree`, `token_maker`.
- **Widget scripts** (`static/js/widgets/<name>.ai.md`): `craft_bench`,
  `craft_paint`, `craft_rules`, `dynamic_surface`, `entity_posts`,
  `entity_tooltip`, `entity_type_editor`, `groups`, `header_motion`,
  `discover_sky`, `header_sky`, `image_upload`, `permissions`, `put_on_page`, `relation_graph`,
  `shop_inventory`, `shop_stock_fill`, `topbar_tools`.
- **A plugin's own scripts** (`internal/plugins/<slug>/static/js/<name>.ai.md`):
  maps `map_widget`; quests `quest_board`; timeline `timeline_river`,
  `timeline_viz`, `timeline_widget`. Other plugins cover their scripts in the
  plugin's `.ai.md`.
- **The effects engine:** `static/js/fx/fx.ai.md`. Its asset maker is `tools/forge/`.
- **Example extensions:** `extensions/example-wasm-go/`, `extensions/example-wasm-rust/`.

## Skills

`.claude/skills/`: `ui-and-motion` before any visible change, `dice-making` before
a dice set or crit effect, `effects-forge` before a visual effect. The rest are
general motion and UI helpers from outside authors (`THIRD-PARTY.md`).

## Templates

- `templates/module-ai.md.tmpl`: start a new plugin or widget `.ai.md` from this.
- `templates/decision-record.md.tmpl`: the ADR format.

## Other documentation

- `docs/build/`: building on Chronicle: game systems, widgets, extensions, WASM, API apps, built-in plugins.
- `docs/deployment.md`, `docs/RESTORE-DRILL.md`, `docs/operator-diagnostics.md`: running a server.
- `docs/api/openapi.yaml`: the REST API. `docs/system-*.md`: what a game system package can bring.
- `docs/player-character-claiming.md`: how players get their characters.
- `CONTRIBUTING.md`: setting up and sending a change. Root `README.md`: the overview for people.
