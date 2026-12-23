# Glossary

## Table words

- **TTRPG**: tabletop role-playing game, such as D&D, Pathfinder or Draw Steel.
- **Campaign**: a series of connected game sessions, and in Chronicle everything that belongs to it.
- **Session**: one evening of play. The app calls it a game night.
- **PC / NPC**: a character run by a player / by the game master.
- **GM (Game Master)**: runs the game. D&D says DM (Dungeon Master), Draw Steel says Director. The app uses the word the campaign's game system uses.
- **Homebrew**: rules, items or content a table makes itself.
- **SRD (System Reference Document)**: game rules a publisher released for free use.

## Who is who

- **Site admin**: runs the server. The first account becomes one.
- **Owner**: owns a campaign; one per campaign.
- **Scribe**: writes and edits pages.
- **Player**: reads what they may see, and owns their own character.
- **DM team**: the Owner plus the co-DMs the Owner chose. Only they see GM-only content. Rules: `.ai/conventions.md`.
- **Guest**: joined with a guest code, has no password.
- **Operator**: the maintainer, who reviews and deploys Chronicle itself.

## How Chronicle is built

- **Plugin**: a feature in `internal/plugins/`, with its own handler, service, repository and markup.
- **System**: a game's rules and data as an external package. A site admin installs it; `internal/systems/` only loads it.
- **Widget**: a piece of UI that mounts on a `data-widget` element and loads its own data.
- **Add-on (feature)**: a plugin or system a campaign can turn on or off.
- **Entity**: anything in a world (character, place, item). People see the word "page".
- **Entity type**: the template for a kind of page: its fields and layout. A new campaign starts from a genre preset (`internal/plugins/entities/genre_presets.go`).
- **Fields data**: the JSON that holds an entity's field values.
- **Entry**: a page's main text, stored as TipTap JSON plus the HTML made from it.
- **Post**: an extra text section on a page.
- **Block**: a part placed on a page, a dashboard or a category page.
- **Fragment**: a piece of HTML returned to an HTMX request.
- **Layout**: the shell around a page: head, navigation, footer.
- **Guard**: a check in `tools/` or `internal/wire/` that fails CI when a rule is broken.
- **ADR**: a recorded decision in `.ai/decisions.md`.
- **Sign-off**: the operator's yes on a card on the Sign-offs page (`.ai/signoff-cards.md`).
