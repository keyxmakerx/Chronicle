# My Game for Chronicle

A game system package: JSON data, and optionally JavaScript widgets and a YAML
rulebook, read by [Chronicle](https://github.com/keyxmakerx/Chronicle). There is
nothing to build. The Chronicle application and the Foundry module are separate
repositories.

| File | When to read |
|------|-------------|
| `.ai/creating-a-system.md` | Adding or changing the system, step by step |
| `.ai/architecture.md` | What Chronicle does with each file, and every manifest key |
| `.ai/conventions.md` | Naming and writing rules for the JSON |

## Rules

1. Never include content that may not be shared. Every item has a `source`.
2. `manifest.json` sits at the root and `data/<category slug>.json` holds each
   category's items. One system per repository.
3. `id` never changes after the first release: campaigns are tied to it.
4. `"api_version": "1"` and `"status": "available"`. Without the status, Chronicle
   lists the system but never loads it.
5. Leave `version` out. The release tag is the version.
6. The character preset has `"category": "character"` and a slug ending in
   `-character`.
7. A displayed property is text or a number, never an object or a list.
8. No scripts such as `.sh` or `.py` in a release: Chronicle refuses the package.
   Keep tools out of the ZIP with `export-ignore` in `.gitattributes`.

## Style

2-space indent, no trailing commas. Slugs are `lowercase-hyphenated`, field keys
`snake_case`, category slugs plural.
