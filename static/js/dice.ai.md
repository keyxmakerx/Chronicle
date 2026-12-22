# dice.js and dice/

Thrown 3D dice for any roll on the site (`window.Chronicle.dice`).

**Why it is split this way.** Rolling is a game rule; drawing is a show. `dice.js`
decides every value and every crit before anything is drawn, so a roll made with
motion Off, under Calm, or in a browser without WebGL gives the same numbers a
throw would show. `dice/engine.js` only shows them.

**Loading (ADR-063).** `boot.js` puts a stub `Chronicle.dice` on every page. The
first `roll()` or `catalogue()` fetches `dice.js` from the hashed URL on the
layout's `#chronicle-dice-src` element. `dice.js` then imports
`/static/js/dice/engine.js`, and three.js and cannon-es load on the first throw.
A set or crit file loads only when a roll needs it. Nothing else adds to the page
weight that `TestEveryPageScriptBudget` counts.

**Files**
- `dice.js`: the API. It decides values with `crypto.getRandomValues`, applies
  the crit rules, picks each die's look and announces the result to screen
  readers (`#chronicle-dice-live`). It waits up to 4 s for the engine, the
  libraries and the set and crit files; past that, the roll goes on without its
  dice.
- `dice/engine.js`: an ES module that holds the physics, the table and the
  Jewelled, Confetti glass and Acrylic sets. It also holds all six shows (the way
  a landed number lights up), the crit rules, quality and the catalogue.
- `dice/sets/<key>.js`: one file per set, for every other set. Each calls
  `registerSet`.
- `dice/crits/<key>.js`: one file per crit. Each calls `registerCrit`.
- `dice/crits/kit.js`: what several crits share, so no crit copies it.
  `pictures(folder, names)` loads a crit's painted pictures from
  `dice/tex/<folder>/<name>.webp` (awaited at the top of the crit's file) and
  `paint()` lays one on the table, blended so it never shows its square.
- Six crits: God-light, Dragon's eye and Burning seal for a success; Rot,
  Grasping pit and Rift for a fail. Retired crit names still saved in picks or
  rolls play their nearest one (`CRIT_MOVED` in the engine, `retiredCrits` in
  the rolls plugin; keep the two equal).
  `critScene` holds a crit's own objects, clips the die against planes
  (`clip`, for a die that sinks or blows away) and puts the die back as it
  was at the end. `numeral` draws the landed number flat on the page.

**Cut gems and crystal.** A set may ask for a `cut`: sharp facets ground off every
edge and corner round a flat table per face (`cutBevel`), in place of the rounded
rim. The physics keeps the plain solid. `see: 'crystal'` draws solid clear stone: a
shader follows each ray through the convex die (in through the surface, out through
the first facet it meets or reflected on past the critical angle), deepens the colour
with distance, shows the far tables' ink mirrored, splits the colours slightly in HD,
and sees the table under the die (the page's colour, the die's shadow and a caustic).
The planes and each table's place in the face atlas reach it in a small float texture
(`crystalData`). It needs HD; Basic draws the same set as blended glass. Stones see a
sharper copy of the studio with strip lights (`environment().cube`), which the
jewelled set's corner gems also see. The far ink is read blurred and faint, so the near number reads first. A crystal set may also add `crystalInner`, GLSL for light inside the stone (met along each stretch a ray crosses, on its own clock), and a colour may set the `floor` its stone sees and a `fluor` glow (a ruby's daylight red). Crystal stones and settings are lit by the jeweller's tents (`jewelEnv`: a dark tent with bright softboxes for metal, a white tent with black cards for stones), built once per environment the first time a die needs them; other sets keep the studio. A set or colour may name a `setting` (`settings.js`, `registerSetting`): metal and small stones built over the die's corners and edges to hold it, from the kit's worn metal and tent-lit stones. The Cut gems set (`sets/gem.js`) uses cut and crystal.

**Stones with something inside.** A crystal colour may carry its own `inner` (the same GLSL as a set's `crystalInner`) and `tex`, a painted picture it reads as `uCrTex` (`dice/tex/stone/`, mirrored where it repeats). `room: 'night'` lights the stone in the dark, for magic that is its own light. Each colour is its own shader program. In Basic such a stone is not drawn as glass: `crystalLite` runs `inner` once per pixel over a plain body, which costs about what a solid die does. Polished stones (`sets/stones.js`) are painted slabs read at a few depths under the polish; Spellglass (`sets/spellglass.js`) is clear glass with flames, a storm, painted scenes and more in the middle. `loadSets(keys, looks)` also waits for the pictures `looks` (`[{ kind, colour }]`) need; but no longer than two seconds: a die drawn before its picture arrives shows a plain stone. A still roll shows one moment of what moves inside.

**Beside the throw.** The engine also exports the die, light and teardown pieces the
Dice tray builds its own flat-drawn scene from (`makeDie`, `coloursOf`, `environment`,
`highlight`, `clearHighlight`, `disposeDie`, `libs`, `shadowTex`, `STEP`); see the rolls
plugin's `.ai.md`, "The Dice tray". The tray imports the engine by the same bare URL as
`dice.js`, so there is still one copy.

**Module identity.** Set and crit files `import … from '../engine.js'`. Every
importer must name the engine by the same bare URL, or the browser runs two
copies with two registries. That is why `dice.js` imports it with no `?v=`.
Unversioned static files are always revalidated. Only keys in `SET_KEYS` and
`CRIT_KEYS` are ever imported, and library URLs must be same-origin `/static`
paths. Adding a set or crit means adding its key to that list in `engine.js`
and to the matching list in the rolls plugin's `model.go`, which is what the
server accepts as a saved pick (`TestDiceKeysMatchEngine` holds the two
together). The Foundry module vendors every set and crit file and lists
them in its `scripts/_dice-engine.mjs` (`DICE_SET_FILES`, `DICE_CRIT_FILES`).

**API** (full detail in the header of `dice.js`)
- `roll(groups, opts)` resolves `[{ label, values, crits }]`.
  - It resolves when the dice land, or at once for Calm, still and undrawn rolls.
  - `onSettle(points)` fires at the same moment, with where each die rests.
  - `onEnd()` fires once the dice have gone.
- A die can carry its own `value`, `set`, `colour`, `succ`, `fail`, `crit` and
  `counts`.
- A roll's look (`set`, `colour`, `succ`, `fail`, `quality`) comes from, in order:
  the die's own fields, the roll's `opts`, `opts.table`, the page's
  `Chronicle.diceTable`, then the defaults. A colour belongs to its set, so one
  from the table is only used with the table's set. An empty or unknown name is
  the default.
- `opts.crits(group, values, index)` is the game system's crit rule. Without one,
  a natural 20 or 1 on a counting d20 crits.
- `catalogue()` lists every set with its colours (swatch and glow), every crit
  (`what`, `echoWhat`) and `defaults`, for pickers. `defaults` is also on the
  loaded `Chronicle.dice`; the stub only has `catalogue()`.
- `portrait({ set, colour, value, px })` resolves a PNG data URL: one d20 of
  that set and colour resting with `value` up (default 20), seen from above, drawn
  by the engine itself so a picker shows the real die. Every portrait comes from
  one small hidden table that is kept for the page (one WebGL context however many
  sets), one at a time; each is cached per set, colour, value and size, and its
  face images are dropped once the picture is taken. It rejects without WebGL, and
  the caller draws its own stand-in. The stub doesn't have it: call `catalogue()`
  first.
- `opts.host` throws inside an element (positioned) instead of over the page: the
  start point is read in the host's pixels, nothing is kept clear for the top bar,
  the die is drawn larger for the space and the light sits higher so its shadow
  keeps its length. With `opts.keep` the dice stay resting there until the next
  roll on that host or `stop(host)`.
- `stop(host)` clears the dice thrown into `host`; `stop()` clears the page's table. Called before the files arrive, it still stops the
  rolls already asked for.
- `roll()` rejects only when a roll is refused (an unknown die, an impossible
  value) or `dice.js` itself can't load (the stub gives up after 10 s).

**Defaults:** Jewelled set, onyx colour, God-light crit success, Rift crit fail,
quality Auto.

**The campaign's picks.** The rolls plugin stores them (`campaign_roll_settings`,
`GET/PUT /campaigns/:id/rolls/settings`) and the Director sets them on Customize's
Dice tab (`dice_customize.js`). The Table tab (`table.js`, on every campaign page
for members) reads them and sets `Chronicle.diceTable` to the look of this
person's own rolls: their own picks (kept with their account,
`GET/PUT /campaigns/:id/rolls/my-dice`) where the Director lets players pick and
the set is on offer, else the campaign's. Shop, crafting and hero-builder rolls
name no look and so pick it up from there. Every roll carries the dice the server
settled for its roller (`rollerDice`), and the Table throws each roll, anyone's,
with `opts.table` set to those (`Chronicle.rollDice.forRoll`), so a player's
dice go with them to every screen. A roll that carries none (made before rolls
carried them) is thrown in the campaign's look. Until the settings arrive, rolls
use the defaults.

**Crits in one throw.** The grand plays on one crit die. A die that counts goes
before one that doesn't, a success before a failure, then the die nearest the
middle. Other crits of the same kind echo just after the grand. Crits of the other
kind play their table's echo after the grand's peak.

**Motion and skipping**
- `html[data-motion]` (set by `theme.js`) decides how much moves. Under `calm` the
  dice are set down with the decided face up and fade in, with no throw and no
  crits.
- `off`, or the device's reduce-motion setting, draws nothing.
- A press on the page itself, or Escape, Space or Enter with no control focused,
  skips the animations, not the result: the dice stay 3 s with their numbers lit.
  A second press clears them. A press on a link or control (following a link to
  another page, opening a menu), typing, shortcuts and Tab leave the dice rolling
  (`meantForDice` in `engine.js`).

**Quality**
- Auto starts from hints (a software renderer or small device is Basic) or the
  cached device test. It steps down one costly layer at a time when frames run
  long.
- The device test runs once, when the page is idle after the first throw. It is
  skipped where hints already say Basic, and stops on the first slow frame.
- `{ capBasic: true }` holds a table to Basic.

The canvas is fixed over the page at z-index 900, under menus and toasts. It has
`pointer-events: none` and `aria-hidden`. A frame that throws ends the roll and
clears the table.

**Memory.** Each throw gets its own renderer, freed when the dice go. Objects every
table reuses (face images, common shapes and materials) are made with `share()`.
three.js ties each object it draws to the renderer that drew it, so `disposeStage`
lets the shared ones go once no table is left, and the next table uploads them
again. The face-image cache keeps the 24 most recent.

**Changing the libraries:** `make dice-vendor` (versions pinned in `package.json`).
Tests: `test/js/dice.test.mjs` covers values, crit rules, the look a roll falls
back to, numbering, symmetry and landing. `test/e2e/table_dice.spec.mjs` (My dice
and the test throw) and `test/e2e/dice_customize.spec.mjs` (the Dice tab) run the
real scripts against a stub of `Chronicle`. `test/js/dice_browser.test.mjs` runs Chromium: loading, throw, skip,
catalogue, and every set playing; `dice_crits_succ_browser.test.mjs` and
`dice_crits_fail_browser.test.mjs` play every crit (their own files so CI runs
them on runners of their own; they play in real time).
