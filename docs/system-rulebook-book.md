# Writing a system's Rulebook book

A system package can ship a **book**. The Rules page then opens as a page-turning
rulebook. The package supplies YAML files that say what is on each page, and
Chronicle draws them. No programming.

## Where the files go

```
your-package/
  manifest.json
  book/
    book.yaml            the cover: title, look, and the list of chapters
    chapters/
      basics.yaml        one file per chapter
      combat.yaml
      ...
    art/
      cover.svg          optional: the drawn cover
    fonts/
      display.woff2      optional: the book's own fonts
```

A package has a book when `book/book.yaml` exists. Files are
[YAML](https://yaml.org): `name: value` lines, `- ` for list items, `|` for
multi-line text indented underneath. Quote a value that is a bare `Null`,
`true` or `false`, or starts with `*`, `[` or `{`.

`book/` is never served as it is: Chronicle checks it, strips what the reader may
not see, and sends the rest. Only the cover and font files `book.yaml` names are
served, to readers who may open the book.

## book.yaml

```yaml
title: Rulebook
mark: DS                 # up to 3 letters, shown as the book's badge
turn: flip               # flip (default), slide, or fade
glossary: rules-glossary.json   # optional: hover definitions from a data file
theme:                   # optional: colours and fonts, all optional
  paper: "#0d1017"
  paper-alt: "#131722"
  ink: "#f2f4fa"
  ink-soft: "#c9d0e0"
  muted: "#8a93a8"
  edge: "#262c3d"
  accent: "#a78bfa"
  heading-font: "Inter, system-ui, sans-serif"
  body-font: "Inter, system-ui, sans-serif"
  ui-font: "Inter, system-ui, sans-serif"   # labels, buttons and the bar
  cover: "#2e2240"       # the leather around the pages (paper look only)
look: paper              # optional: paper, bold, or left out
cover: art/cover.svg     # optional: a drawn cover the book opens from
fonts:                   # optional: the book's own fonts, at most 8
  - family: "Big Shoulders Display"
    file: fonts/big-shoulders-display-latin-900-normal.woff2
    weight: 900          # optional: 100 to 900, default 400
    style: normal        # optional: normal (default) or italic
tabs: [players-screen, how-to-play, combat]   # optional: chapters with a tab
start: players-screen    # optional: the chapter the book opens on
first: how-to-play       # optional: where a first-time reader opens instead
screen: players-screen   # optional: a chapter that drops over any page
terms:                   # optional: extra hover definitions
  edge: A bonus on a power roll.
parts:
  - title: Player's book
    chapters: [players-screen, how-to-play, basics, making-a-hero, combat]
  - title: Director's book
    director: true       # only Directors see this part
    chapters: [running-the-game, monsters]
```

Every key above is optional except `parts`. A key Chronicle does not know is a
mistake and is reported.

- `chapters` names files in `book/chapters/` without the `.yaml` ending. Names
  use lower-case letters, digits and `-`.
- Colours are `#` hex values. Fonts are font names separated by commas.
- `glossary` names a file in `data/`: a list of entries with `name` and
  `summary`. Each becomes a hover definition, and the book gets a **Library**
  that lists every rule and which data entries use it through
  `{@category term}` markup.
- `look: paper` draws pages as paper inside a cover; give it a light `paper` and a
  dark `ink`. `look: bold` is a poster style with dark chapter banners, coloured
  from `accent`. It has no tabs and no contents drawer.
- A book's look, colours and fonts belong to its system. The Customizer never
  changes them.
- `cover` is a drawn cover, `art/<name>.svg`, 400 by 516, cropped to fill. The
  book shows closed on the first open of a visit. Draw the whole cover, title
  included. Scripts in the SVG never run.
- `fonts` lists one entry per weight or style: `family`, `file`
  (`fonts/<name>.woff2`), optional `weight` and `style`. At most 8. Name the family
  in `heading-font`, `body-font` or `ui-font`. Use faces whose licence allows
  redistribution (SIL OFL does).
- Cover and font files are at most 1 MB each. Their names use lower-case letters,
  digits and `-`.
- `tabs` puts one tab per named chapter above a paper book, at most 12. A House
  rules tab is added when the campaign has house rules.
- The book opens on `start`, or on `first` for a first-time reader, or where the
  reader left it. A link ending in `#<chapter>` opens that chapter.
- `screen` names a chapter of quick-reference pages. It is left out of the page
  order and tabs, and drops over any page from a ribbon (or P). A screen page with
  eight or more cards gets a find-by-name box.
- `tabs`, `start`, `first` and `screen` must name chapters listed in `parts`. A
  player never receives one that points at a Director-only chapter.

## A chapter file

```yaml
title: Combat
intro: How a fight runs, from the first turn to the last.
pages:
  - title: Your turn
    blocks:
      - text: |
          On your turn you get a **main action**, a **maneuver**, and a
          **move action**. A hit can leave a target [[bleeding]].

          A blank line starts a new paragraph.
          - A line starting with a dash is a list item.
      - type: flaps
        items:
          - title: Main action
            text: Usually an ability.
          - title: Maneuver
            text: Something quick, like standing up.
```

Chapters, pages and blocks can all carry `director: true` to show them to
Directors only.

A page with `wide: true` spans both pages of the spread, and `columns: true`
flows its blocks into two columns.

**Tying content to a rules entry.** `entry: <category>/<slug>` names an entry of
your data, so each campaign's readers see their own version of it.

- On a chapter (a class's own chapter): a reader whose campaign left the entry out
  never gets the chapter or links to it. One who reads it rewritten gets a single
  page with the campaign's text.
- On a `cards` or `flaps` item with no `text:`: the item takes its text from the
  package's data, so a rule is written once in `data/*.json`. Any category in the
  manifest works. The title is the entry's name, the text its `description` (or
  `summary`), and a card's summary the entry's summary. Properties are never used.
- An entry that is not found shows Directors the item with a problem line. Players
  do not get the item.

### A rules-index chapter

A chapter can name a manifest category instead of pages. Chronicle makes the pages
from the data file, so the book always lists every entry:

```yaml
title: Abilities
intro: Every hero ability, one page per class.
index:
  category: abilities      # a manifest category; its data/<category>.json
  group: class             # optional: one page per value of this property
  other: Common abilities  # optional: the page for entries without one
  filters: [level, type, action_type]  # optional: choices to narrow a page by
  sections: level          # optional: head the entries by this property
  tiers: [tier1_display, tier2_display, tier3_display]  # optional
```

- With `group`, each value gets its own page, in order (a `level` group reads
  Level 1, Level 2, Level 10). Without it the entries run A to Z, `per-page` to a
  page (40 unless set, at most 100).
- Each entry folds down to show the category's manifest fields and its
  description.
- `filters` (up to 6) puts a tab over the list for each property, listing the
  values on that page. A property may hold one value or a list. A tab with fewer
  than two values is left out.
- `sections` sorts each page by a property and heads each run with its value.
- `tiers` (up to 4) draws those fields as a power roll's result tiles.
- `filters`, `sections` and `tiers` may not name a `gm_only` field, since its values
  would reach players. Elsewhere a `gm_only` field shows to Directors only.
- `director: true` on the chapter keeps the whole index for Directors.
- A chapter has `index` or `pages`, never both. An index chapter cannot be changed
  in a campaign's book editor; it follows the package.
- For a category that is a character choice (ancestries, kits), the index lists
  what each reader has in their campaign: its own entries, rewritten entries, and
  no left-out ones.

### Writing text

- `**bold**` and `*italic*`.
- `[[term]]` underlines a word and shows its definition on hover, tap or
  keyboard focus. `[[term|what to show]]` shows different wording.
- `[[@category/slug|what to show]]` names one rules-index entry
  (`[[@abilities/conduit-reap-5-piety|Reap]]`) and opens it in a card on the page.
  It works only when a rules-index chapter in the reader's book lists that entry.
- A blank line starts a new paragraph; a line starting with `- ` is a list item.

## Blocks

Every block is one item under `blocks:`. Plain text needs no `type`.

| Block | What the reader sees | What you write |
|---|---|---|
| text | Paragraphs | `text:` |
| callout | A highlighted box | `title:`, `text:` |
| roll | Dice they can roll, with the result's band highlighted | `dice:` (`NdM`, 1-10 dice of 2-100 sides, like `2d10`), `label:`, `modifier: true` to offer a bonus picker, `bands:` |
| cards | A row of cards that unfold for detail | `items:` each with `title:`, `summary:`, `text:`, and optionally `entry:` (see "Tying content to a rules entry"), which may stand in for the title and text |
| flaps | Headings that open to explain | `items:` each with `title:` and `text:`, or `entry:` alone |
| example | A worked example, stepped through line by line | `title:`, `steps:` (a list of text) |
| creature | A creature as heroes see it; Directors also see its numbers | `name:`, `tagline:`, `look:`, `notice:` (list), `stats:` (list of `label:`/`value:`), `note:` |
| note | A Director's note | `text:` (always Director-only) |
| links | Buttons that turn to other chapters | `title:`, `items:` each with `title:`, `summary:`, `chapter:` (a chapter name), and optionally `entry:` as on cards: a rewritten entry's button shows the campaign's name and summary, a left-out one's goes, and the campaign's own entries follow the links as cards |
| contents | Every chapter the reader can see, with its page; a pick turns to it | `title:` (optional) |
| widget | One of the package's own widgets, for things no block covers | `widget:` (a slug from `manifest.json`'s `widgets`) |

A roll's `bands` go lowest first. Every band but the last has `max:`, the
highest total it covers:

```yaml
- type: roll
  dice: 2d10
  label: Power roll
  modifier: true
  bands:
    - max: 11
      label: Tier 1
      text: A weak result.
    - max: 16
      label: Tier 2
      text: A solid result.
    - label: Tier 3
      text: A strong result.
```

A creature's `stats` and `note` are Director-only: players see the creature's
look and what they notice, and a `?` where the numbers would be.

A widget block that wants the book to turn to a chapter dispatches a bubbling,
cancelable `rulebook:goto` event from inside its page, with
`detail: { chapter: '<chapter name>' }`. The book cancels the event when it turns.
When it is not cancelled, the widget should follow its own link.

## Player and Director

A Director is the campaign owner or a member granted Director visibility.
Directors see everything and can switch to the player view. Players receive
only the player view: Director-only parts, chapters, pages, blocks, creature
numbers and notes never leave the server.

## Editing a campaign's copy

Directors change their campaign's copy with **Edit** on the Rules page: rewrite a
page, add pages, add a house-rules chapter. Package files are never touched, so an
update never overwrites a campaign's edits. A page edited by the campaign and since
changed by the package is flagged, so the Director picks which text to keep. The
campaign's AI can write house rules too; the owner reads them before anything is
saved.

The editor downloads the campaign's copy as a zip of these same files, with
house-rules chapters as `house-<name>` files in a "House rules" part, so an author
can fold changes back into the package.

## When something is wrong

Chronicle checks every file when the Rules page opens. A chapter with a
mistake is replaced by a page saying so: Directors see the file, page, block
and problem; players see only that the chapter could not load. The rest of the
book still works.

Limits: 200 chapters, 200 pages per chapter, 60 blocks per page, 60 items per
block list, 1 MB per file.
