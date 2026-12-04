# Trial: audit, then make one of each

A first, small job to see how this works. Four areas: items, shops, cards and
dice. For each, look over what Chronicle has, say what you'd improve, and make
one new example. Keep it short; quality over quantity.

Read `chatgpt/README.md` first. Everything you make must be original (no
characters, art or names from existing games or books).

## Where to look

| Area | Read these | What it is |
|---|---|---|
| Items | `internal/plugins/armory/.ai.md` (Purpose), `static/js/widgets/item_look.js` (header comment) | Items are pages in a campaign. An item can have a "look": a small stage where it glows, strikes or flares. |
| Shops | `static/js/widgets/shop_room.js`, `shop_storefront.js`, `shop_inventory.ai.md`, `shop_stock_fill.ai.md` | A shop is a page with stock and prices. Players visit a drawn shop room (this one uses the paper look on purpose). |
| Cards | `internal/plugins/decks/.ai.md` ("A deck", "The card", "Card pictures") | Card decks a Director builds and deals to players. A card has a name, words, a kind, corner text, an optional picture, and a back. |
| Dice | `internal/plugins/rolls/.ai.md` ("The Dice tray", "Customize › Dice") | Each campaign picks a dice set and colourway; players may pick their own. Dice are thrown in 3D. |

You can't run the app, so judge from the code, comments and docs. Say when you
are guessing.

## What to send back

Put everything in one folder, `chatgpt/from-chatgpt/trial-one-of-each/`
(Key Maker will add it for you):

1. `audit.md`: for each of the four areas, at most five points. Each point says
   what a player or Director would notice, why it matters, and what you'd do.
   Plain words; no code needed.
2. One example per area, in the form Chronicle can actually use (see
   "Assets Chronicle uses" below; a standalone painting can't be dropped in
   for most of these):
   - **Item**: name, a two-sentence description, and its colours as three
     roles (body, trim, detail) in hex. A reference picture in the style of
     the examples, same angle and plain background, so it can be modelled.
     For its look, a short written spec of what it does when it glows,
     strikes and flares (a storyboard of three frames helps).
   - **Shop**: name, keeper, six to eight goods with prices in gold, silver
     and copper, and one new room part (a display unit, a prop or a wall
     piece) as an SVG.
   - **Card**: name, words, kind, corner text, and the face picture at the
     card's shape. For the back, pick from the deck looks that exist, or
     propose one new emblem as an SVG.
   - **Dice**: a set name, a one-line note, and three colourways in the shape
     the set files use, plus one reference picture of the d20.
3. `notes.md`: anything you weren't sure about, and what you'd try next.

## Assets Chronicle uses

Look at the example files before drawing. Chronicle draws most of its art
itself, so what helps most is art and data in the same form.

| Area | How Chronicle draws it | Examples to open | What fits |
|---|---|---|---|
| Item pictures | Built as 3D models, then painted, recoloured in the browser from three colour roles. 1024×1024 and 512×512 WebP; each file is four tiles: the picture in greys, then the body, trim and detail masks. | `static/img/made/l/amulet.webp`, `static/img/made/l/anvil.webp`; how they are made: `tools/made-items/README.md` | A reference picture matching that angle, lighting and painted style on a plain background, plus the three colour roles. Not a finished full-colour painting. |
| Item looks | Drawn live in code from a fixed gallery of effects. No image files. | `static/js/widgets/item_look_fx.js` (the `LOOKS` gallery) | A written spec and a storyboard. |
| Shop rooms | One SVG scene per view, 1200×700, built from parts (walls, display units, counters, props, lights) drawn in code. Literal colours. | `static/js/widgets/shop_room_parts_trades.js`, `shop_room_counter.js` (header comments) | An SVG part with literal colours and no text, sized for a 1200×700 room. |
| Card faces | Any uploaded image, cropped to fill the card (standard 5:7, tall 7:12). Chronicle draws the name, words and kind itself. | `static/css/decks_card.css` (`.dk-pic`) | A PNG or WebP at 5:7, about 1000×1400, subject centred, no text in the picture. This is the one place a finished painting drops straight in. |
| Card backs | No picture. Drawn from the deck's look: a material and an emblem. | `internal/plugins/decks/.ai.md` ("The card") | An emblem as a one-colour SVG. |
| Dice | Each set is a script that paints its textures, with colourways as data (name, note, hex colours). | `static/js/dice/sets/amber.js` (the colour table at the top) | Colourways in that table's shape and a reference picture. |

If you also make an HTML mockup, keep it to one file that works on its own.

## Look

- Tool screens follow Chronicle's one UI standard, the Material look
  (`.ai/ui-standard.md`). The shop room and player-facing pages may use the
  paper look; nothing else should.
- Controls: the lightest that fits (a quiet word, then a tab, then an icon; a
  button only for real commands). No "Show all ▾" buttons.
- Show light and dark where you mock up a screen.
- A card's kind must be shown with a word or sign as well as colour.
