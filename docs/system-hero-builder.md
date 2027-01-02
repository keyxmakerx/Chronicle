# The hands-on hero creator

A game system can ask for the creator's hands-on look: the hero stands in the
middle, the system's own sheet shows under it as it will be, and the player
drags pieces onto it from a list at the side. Without this the creator walks
through the same choices as steps.

Everything it offers still comes from the character preset and its fields: the
steps, what a pick gives, the characteristics, pictures
([system-hero-pictures.md](system-hero-pictures.md)). This block only turns the
look on and says what a piece brings with it.

## In `manifest.json`

```json
"entity_presets": [{
  "slug": "drawsteel-character",
  "creator_build": {
    "sheet": "character-sheet",
    "suggest": {
      "class": {
        "Fury": {
          "subclass": ["Berserker"],
          "kit": ["Mountain"],
          "ability": ["Brutal Slam"],
          "skill": ["Lift"]
        }
      }
    },
    "icons": { "career": { "Sailor": "anchor" } }
  }
}]
```

- `sheet` is one of the package's own widgets. It is mounted without a page:
  `data-campaign-id` and `data-fields-data` (`{"name", "fields_data"}`) are all
  it is given, and its `update(el, fresh)` is called with a new mount after each
  change. Leave it out and only the hero is drawn.
- `suggest` is step, then entry, then what it fills: another step's field key, or
  `skill`, `language`, `perk` or `ability` for the choices a pick leaves open. It
  lists names as the entries spell them.
- `icons` is step, then entry, then the name of a Font Awesome solid icon for an
  entry without a picture of its own. Without one the entry shows its first letter.

## What a suggestion can and can't do

- It fills only what is still empty, and only after the player picks the entry.
  Undo takes the whole move back.
- An entry the Director keeps out, or marked Ask first, is never filled in. The
  player is told it was left for them.
- The server checks every pick when the hero is made, so a suggestion gives
  nothing the player couldn't pick by hand.
- An entry made for one campaign has no suggestions, unless it replaces one of
  the system's: then it brings that one's, as far as they still fit.

A wrong step, kind or widget is left out with a line in the package's warnings.
At most 200 entries a step and 24 names a list.
