# Card borders for a system's pick-list entries

An entry in a system package's `data/*.json` (an ancestry, a class, a kit...) can
ask for a decorative border around its card in the hero creator. Two details do it:

| Detail | What it is |
|---|---|
| `card_border` | The border's key, from the list below. |
| `card_colour` | The colour the border's coloured parts take, written as `#` and six hex digits, for example `#c4243a`. Optional. |

```json
{
  "slug": "stoneborn",
  "name": "Stoneborn",
  "source": "custom",
  "properties": {
    "card_border": "carved-stone",
    "card_colour": "#e0a030"
  }
}
```

Both are plain text details, so they go in `properties` like any other scalar.
The hero creator never lists them as facts on the card or in the entry's sheet.

## The borders

| Key | Shown name | Colour used when `card_colour` is left out |
|---|---|---|
| `carved-stone` | Carved stone | `#e0a030` |
| `earth` | Earth | `#b08a5a` |
| `fire` | Fire | `#d9622b` |
| `ice` | Ice | `#8fd8ff` |
| `storm` | Storm | `#6fa8dc` |
| `glass` | Glass | `#58c4d8` |
| `glass-smoke` | Smoke glass | `#9aa3ad` |
| `glass-sea` | Sea glass | `#4fb8a8` |
| `glass-rose` | Rose glass | `#e58fb0` |
| `glass-midnight` | Midnight glass | `#a78bfa` |
| `rune-metal` | Rune metal | `#3fc8d4` |
| `great-rune` | Great rune | `#b48cf2` |
| `mechanical` | Boiler works | `#6fa8dc` |
| `thorn-glass` | Thorn glass | `#c4243a` |
| `scales` | Scales | `#2fb5a4` |
| `vine` | Vine and wood | `#6fae4f` |

The key is matched exactly (lower-case). Chronicle owns the pictures; a package
cannot add a border or supply its own picture.

## What a wrong value does

- A `card_border` that is not text, or not one of the keys above, gives a plain
  card. The entry still works; nothing is shown to the player.
- A `card_colour` that is missing, not text, or not `#` plus six hex digits
  (`#fff` and `red` are both wrong) takes the border's own colour from the table.
  Upper-case digits are fine and are read as lower-case.
- A `card_colour` with no `card_border` does nothing.

An entry written in the campaign itself is checked when it is saved: a key outside
the list, or a colour that is not six hex digits, is refused.

## Where borders show

Only the hero creator's stage look, its default, draws borders. The classic look
(`?look=classic` on the address) never does. The "make your own" card and the list
view stay plain. The parts of a border made to take colour take the entry's
colour; the rest of the picture stays as drawn.

## Who else can set a border

- **The writer of a campaign's own entry**, a player with permission or a
  Director, picks its border in the "Card border" row of the entry form. It is
  saved with the entry, and a Director can change it later.
- **The campaign's Owner** can pick a different border, or none, for any card on
  the Customizer's Hero creator page. That choice wins over the package's
  `card_border` and `card_colour` for everyone in the campaign, until the Owner
  resets it.
