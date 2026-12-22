# craft_rules: a recipe's "When… then…" rules, and how they look

`data-widget="craft_rules"` mounts the crafting rules editor: one recipe's
rules over a calendar, a strip of the next 30 days showing when each is on, and
a **How it looks** tab that dresses each moment with item-look effects. The
crafting app (`internal/plugins/crafting`) mounts it on a stored recipe and
saves; the admin Design Lab (`/admin/design-lab`) runs demo recipes and saves
nothing. The server carries the rules out at the project roll
(`internal/plugins/crafting/verdict.go` and `roll_extras.go`).

## The parts

Loaded together on sight (`coreWidgets` in `internal/app/routes.go`):

| File | Owns | Global |
|---|---|---|
| `sky_world.js` | Day count and moon phases, so a rule's "full" is the day the calendar page shows full | |
| `item_look_fx.js` | The shared effects engine, from the item Look block | `ItemLookFX` |
| `craft_rules_logic.js` | What a rule means: cleaning, the calendar read into days, status, verdict, the sentence, the AI brief and paste. Pure | `CraftRules` |
| `craft_rules_stage.js` | The bench a moment plays on | `CraftRulesStage` |
| `craft_rules_editor.js` | The "When it can be made" tab: timeline, rule cards, common rules, copy and paste for an AI | `CraftRulesEditor` |
| `craft_rules_looks.js` | The How it looks tab | `CraftRulesLooks` |
| `craft_rules_more.js` | The "If it goes wrong" and "Extras" tabs | `CraftRulesMore` |
| `craft_rules.js` | The glue: attributes, the injected CSS (prefix `crr-`), reading the calendar, header and tabs | registers `craft_rules` |

Attributes: `data-campaign-id` and `data-calendar-id`. The Design Lab passes
`?campaign_id=&calendar_id=` through to them.

The crafting app sets `el._craftApp = {recipe, lists, save}` before mounting:

- `recipe` is `{id, name, ings: [[qty, name]], goal, roll, liquid, rules, looks, extras}`,
  with the rules as the AI writes them. The editor then shows that one recipe
  and no sample rules.
- `lists` fills the pickers: benches, marks, skills, items, recipes, tables and
  each table's rows.
- `save({rules, looks, extras})` is called after every change.

## A rule

As the AI writes it, and as `CraftRules.ruleData` emits it:

```json
{"when": [{"kind": "moon", "moon": "The Lantern", "phase": "full"}],
 "then": {"kind": "edge"},
 "chance": "1 in 4",
 "players": "book" | "whenItHappens" | "secret",
 "bookLine": "Brewed under a full Lantern…",
 "look": {"spots": {"window": {"look": "dawn"}, "heat": {"move": "dim"}}, "words": "Not tonight"},
 "draft": true}
```

- **when**: up to 3 conditions, all must hold ("or" is two rules). Kinds:
  `moon` (`moon`, `phase`: one of the eight phase names, `waxing`, `waning`,
  or a hand-set moon's state `full|half|crescent|dark|vanished`), `event`
  (`event`), `rolled` (`event`, `result`), `weather` (`weather`), `season`
  (`season`), `time` (`dawn|day|dusk|night`), `bench`, `ingredient` (`mark`),
  `maker` (`skill`), `always`. The last four have no day, so the timeline
  can't place them and says so.
- **then**: `only`, `cannot`, `edge`, `bane`, `points` (`amount` -10..10),
  `extra` (`amount` 1..3), `fine`, `becomes` (`item`), `mark` (`mark`),
  `quirk`/`mishap` (`table`), `discover` (`recipe`), `say` (`text`).
- **chance**: `always` (left out) or `1 in 2|3|4|6|10|20`. An `only` rule is
  always.
- **players**: in the recipe book (with an optional `bookLine`), shown on the
  bench when it fires, or the Director's alone. A secret rule has no look.

`cleanRule` reads that or the editor's own form (`players: 'shown'`, `line`)
and returns the editor's form, or null when no condition or effect is known.
Strings are capped (`LIMITS`); a recipe holds at most 40 rules.

Names are kept as the calendar spells them and never guessed. A name the
calendar doesn't have flags the rule and keeps it off. Rules from an AI arrive
with `draft: true` and count for nothing until the Director presses Approve.

## What the editor says

- **Status** (`CraftRules.status`) never predicts what it can't know. A
  hand-set moon's future is unknown, so its rule waits for the Director. Weather
  and events are known only so far ahead, so those say "before" a day. "Never
  happens" is only for two cycling moons that never meet in those phases.
- **Verdict** for a day (`verdict`): a certain "can't be made" wins. With any
  "only then" rule, at least one must be on. An edge and a bane cancel. Chance
  rules show as "maybe".
- **Cancelled**: a rule whose every day is also a certain "can't be made" day
  names the rule that cancels it.

## Reading a real calendar

A part that fails is left empty rather than failing the editor.

| Read | Gives |
|---|---|
| `GET /campaigns/:id/calendars/:calid` | months, moons, seasons, today |
| `…/events?year=&month=` (each month the 30 days cross) | events; a repeating one's `occurrences`, minus `skipped` |
| `…/events/index` | every event's name for the picker (`truncated` is surfaced) |
| `…/rolls?year=&month=` | rolled events' results by day |
| `…/events/:eid/roll?year=` | a rolled event's possible results |
| `…/weather/days?year=&month=` | the day's weather (`preset_label`, `icon`) |
| `…/weather/settings` | the campaign's weather kinds (Director only; may fail) |

When there is no calendar, or it can't be read:

- **In the crafting app** the editor starts with `noCal`: no day strip, and no
  moon, event, weather or season kinds. Rules about the bench, the maker and
  every time still work.
- **In the Design Lab** it shows the demo calendar and says so.

Weather pictures follow the calendar's six (`clear`, `cloud`, `rain`, `snow`,
`storm`, `fog`). `WEATHER_TABLE` pairs the built-in kinds with them, and
`craft_rules_logic.test.mjs` pins it to the generator's presets.

## If it goes wrong, and Extras

A recipe's extras are cleaned by `CraftRules.cleanExtras`, which must match the
server's `CleanExtras`; `test/js/fixtures/craft_extras_clean.json` pins both.
What each setting does at the roll is in the crafting plugin's `.ai.md`.

- "If it goes wrong" sets what botched work costs, the quirk table, and a
  chance of a mishap from a table. Table rows are read-only here; they are
  edited on the Rolling Tables page.
- "Extras" holds breakthroughs, mastery, substitutes, finding the recipe by
  experimenting, breaking the made item down, helpers, enchanting an ingredient
  instead of making an item, quality, shelf life and the maker's mark.
- A recipe with "Finding it by experimenting" off can never be found that way.

## How it looks

A moment's look is `{spots: {spot: {look, move}}, words}` over
`ItemLookFX.MOMENT_SPOTS`: `window` the whole time, `heat` while it heats,
`work` while it brews, `bench` at the moment, `result` when it's done. Looks
come from `ItemLookFX.LOOKS`, plus two moves, `shake` and `dim`. An effect added
there appears on the shelf with no change here.

The moments are:

- The brew's success, progress, failure and breakthrough, and one for each of
  the first 20 rows of a recipe's mishap table. The server sends the one that happened with the roll,
  and the Crafting block plays it for the player (`craft_moment_look.js`).
- Each rule players see (not a draft, not secret). These play only in this
  editor.

The stage extends `ItemLookFX.Stage`, so it shares the one clock, sleeps off
screen and follows `html[data-motion]`. Under Off it draws still until Play is
pressed.

## The AI

Chronicle runs no AI of its own, so an answer comes back by paste.

- "Draft it" copies `CraftRules.aiBrief`: how rules work, this calendar's names,
  the campaign's lists, every shape, and the recipe's rules as data. A request
  typed in the ask bar goes with it (`request`, `answerWith`).
- Without a clipboard (a page not served over HTTPS) the brief is shown to
  select by hand.
- "Paste what it wrote" takes one rule, a list, or `{"rules": […]}` through
  `parseAI`, strips code fences, and adds what it can read as drafts.
- "Show what the AI writes" shows each rule's data under it.
