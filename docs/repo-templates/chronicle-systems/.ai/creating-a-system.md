# Creating a system, step by step

You need reference content you may legally share, and an editor that checks JSON.

## 1. Start the repository

Copy this folder into a new GitHub repository, one per game system. Pick an `id`:
lowercase, short, no spaces (`dnd5e`, `drawsteel`). It never changes after the
first release.

## 2. Write `manifest.json`

Put it at the root of the repository.

```json
{
  "id": "mysystem",
  "name": "My Game System",
  "description": "Spells and heroes for My Game.",
  "author": "Your Name",
  "license": "CC-BY-4.0",
  "icon": "fa-dice-d20",
  "api_version": "1",
  "status": "available",
  "categories": [
    {
      "slug": "spells",
      "name": "Spells",
      "icon": "fa-wand-sparkles",
      "fields": [
        { "key": "level", "label": "Level", "type": "number" },
        { "key": "school", "label": "School", "type": "string" }
      ]
    }
  ],
  "entity_presets": [
    {
      "slug": "mysystem-character",
      "name": "Hero",
      "name_plural": "Heroes",
      "icon": "fa-user",
      "color": "#7C3AED",
      "category": "character",
      "fields": [
        { "key": "level", "label": "Level", "type": "number" },
        { "key": "health", "label": "Health", "type": "number" }
      ]
    }
  ]
}
```

- Each category is a browsable page, and its `fields` are what an item shows.
- Each preset is a page type with ready fields.
- Icons are Font Awesome class names.

## 3. Write the data files

`data/spells.json`, named after the category's slug:

```json
[
  {
    "id": "fire-bolt",
    "name": "Fire Bolt",
    "summary": "A mote of fire.",
    "description": "You hurl a mote of fire at a creature or object.",
    "properties": { "level": 0, "school": "Evocation" },
    "tags": ["evocation", "fire"],
    "source": "My Game Core Rules"
  }
]
```

The keys in `properties` match the category's field keys. See `conventions.md`
for naming and writing.

## 4. Map heroes to Foundry VTT (optional)

Name the game on the manifest and the paths on the character preset's fields:

```json
{
  "foundry_system_id": "dnd5e",
  "entity_presets": [
    {
      "slug": "mysystem-character",
      "name": "Hero",
      "category": "character",
      "foundry_actor_type": "character",
      "fields": [
        { "key": "str", "label": "Strength", "type": "number",
          "foundry_path": "system.abilities.str.value" },
        { "key": "ac", "label": "Armour class", "type": "number",
          "foundry_path": "system.attributes.ac.value", "foundry_writable": false }
      ]
    }
  ]
}
```

To find a path:

1. In a Foundry world running the game, create an actor of the hero type.
2. Press F12 and run `console.log(game.actors.contents[0].type)` for
   `foundry_actor_type`. Draw Steel's heroes are `hero`, for example.
3. Run `console.log(JSON.stringify(game.actors.contents[0].system, null, 2))` and
   read the path from the output. It always starts with `system.`.

Set `"foundry_writable": false` on every value the game works out itself, so
Chronicle never overwrites it.

## 5. Publish and install

1. If the repository has scripts or tests, keep them out of the release with a
   `.gitattributes` line such as `/tools export-ignore`. Chronicle refuses a
   package that holds `.sh` or `.py` files.
2. Publish a GitHub release. The tag (`1.0.0` or `v1.0.0`) is the version. A
   source ZIP is enough: attach a `.zip` only if you build one, with
   `manifest.json` at its root or inside one top-level folder.
3. In Chronicle, as site admin: **Site admin > Game systems & modules**
   (`/admin/packages`) > **Add package**, and paste the repository's address.
4. In a campaign, as its Owner: **Campaign settings > Game & features**
   (`/campaigns/<id>/extensions`) > **Game system**, and pick yours.

To test before a release, put the folder at `internal/systems/<id>/` in a
Chronicle development checkout and restart. Do not commit it there.

## 6. Check it

- `/campaigns/<id>/systems/<system id>` lists the categories and their items.
- `/campaigns/<id>/systems/status` shows item counts and warnings.
- A new page can be made from the hero page type.
- With Foundry connected, a hero syncs both ways.

If the system is missing from the picker, open `/admin/systems`: it names the
manifest or file that was skipped and why.
