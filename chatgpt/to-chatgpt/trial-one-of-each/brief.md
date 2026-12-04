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
2. One example per area, each with a picture and a few lines of text:
   - **Item**: a new magic item. Name, a two-sentence description, what its
     look does (glow, strike, flare), and a picture of the item.
   - **Shop**: a new kind of shop. Name, keeper, a stock list of six to eight
     goods with prices in gold, silver and copper, and a picture of the shop
     room or storefront.
   - **Card**: one card for a deck of your choice. Name, words, kind, corner
     text, card face art, and the deck's back.
   - **Dice**: a new dice set. Name, a one-line note, three colourways, and a
     picture of its d20 in each colourway.
3. `notes.md`: anything you weren't sure about, and what you'd try next.

PNG for pictures. If you also make an HTML mockup, keep it to one file that
works on its own.

## Look

- Tool screens follow Chronicle's one UI standard, the Material look
  (`.ai/ui-standard.md`). The shop room and player-facing pages may use the
  paper look; nothing else should.
- Controls: the lightest that fits (a quiet word, then a tab, then an icon; a
  button only for real commands). No "Show all ▾" buttons.
- Show light and dark where you mock up a screen.
- A card's kind must be shown with a word or sign as well as colour.
