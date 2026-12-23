# My Game for Chronicle

A game system package for [Chronicle](https://github.com/keyxmakerx/Chronicle), a
self-hosted TTRPG worldbuilding platform. It gives a campaign:

- searchable reference pages and hover cards (spells, monsters, items, ...)
- page types with ready fields, such as a hero
- the field mappings that sync heroes with Foundry VTT

One repository holds one game system. Chronicle takes one ZIP per release and
expects `manifest.json` at its root, so a repository with several systems cannot
be installed.

## Layout

```
manifest.json                    # The system: categories, page types, fields
data/<category>.json             # Reference items, one file per category
widgets/<slug>.js                # Optional JavaScript widgets
book/                            # Optional rulebook
schema/                          # JSON Schemas, for editor checks
.ai/                             # Documentation for people and AI assistants
```

Two published packages to copy from:
[Chronicle-Draw-Steel](https://github.com/keyxmakerx/Chronicle-Draw-Steel) and
[Chronicle-DnD-5.5e](https://github.com/keyxmakerx/Chronicle-DnD-5.5e).

## Install

Publish a GitHub release (the tag is the version). In Chronicle a site admin opens
**Site admin > Game systems & modules** (`/admin/packages`), chooses **Add
package** and pastes this repository's address. Campaign owners then pick the
system under **Game & features** (`/campaigns/<id>/extensions`).

## Add your own system

See `.ai/creating-a-system.md`.

## Licence

State here what may be shared and under which terms.

- Content reproduced from a published game keeps that publisher's terms.
- A package can hold more than one licence. The single `license` value in
  `manifest.json` cannot say so, so explain it in `LICENSE`.
- Give every item a `source`.
- Never include content you have no right to share.
