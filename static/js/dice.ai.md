# dice.js and dice/

Thrown 3D dice for any roll on the site (`window.Chronicle.dice`). To make a new set or crit, use
the `dice-making` skill.

**Rolling is a game rule; drawing is a show.** `dice.js` decides every value and every crit before
anything is drawn. A roll made with motion off, under Calm, or in a browser without WebGL gives
the same numbers a throw would show.

## Loading (ADR-063)

`boot.js` puts a stub `Chronicle.dice` on every page. The first `roll()` or `catalogue()` fetches
`dice.js` from the hashed URL on the layout's `#chronicle-dice-src` element. `dice.js` imports
`/static/js/dice/engine.js`, and three.js and cannon-es load on the first throw. A set or crit
file loads only when a roll needs it. Nothing else counts toward the page weight that
`TestEveryPageScriptBudget` checks.

## Files

- `dice.js`: start here. The API, documented in full in its header. Values come from
  `crypto.getRandomValues`. It reads the result to screen readers (`#chronicle-dice-live`). It
  waits up to 4 seconds for the files, then the roll goes on without its dice.
- `dice/engine.js`: the physics, the table, the Jewelled, Confetti glass and Acrylic sets, the six
  shows (how a landed number lights up), the crit rules, quality and the catalogue.
- `dice/settings.js`: the metal and small stones that can hold a gem.
- `dice/sets/<key>.js`: one file for every other set. Each calls `registerSet`. A set's `build` can
  add its own pieces to a die or, like the Vampire set's bats, to the scene; its `tick` is told when
  the throw is skipped, and `dispose` must take everything away.
- `dice/crits/<key>.js`: one file for each crit, loaded by its key. The painted crits each call
  `registerCrit` and share `kit.js`. The 3D crits share a stage: `fx3d.js` (flipbook clouds, title,
  lights) and `stage3d.js` (the room dims, a shadow-casting key light takes over, cleanup, and
  `clearTo`, which stops a pulled die short of every other die). Their key files only import
  `twenties.js` (natural 20s), `ones.js` (natural 1s), `feybloom.js`, `vampcrits.js`, `eyes.js` or `wardcrits.js`,
  which register them. `bat.js` is the bat the Vampire set's throw and its crits share; `wardkit.js`
  holds the invented signs, rings and tiles the Warded set (key `runestone`), its throw and its crits share.
  `wyrm.js`, `anvil.js`, `silk.js` and `maelstrom.js` stand alone on that stage and share the
  solid pieces of `bodies.js`. `duel.js` isn't a crit: see below.
- `dice/tex/`: painted pictures, `grim/` for the painted crits, `fx3d/` for the 3D crits,
  `stills/` for a still of each crit (the catalogue gives its URL as `still`) and `stone/` for
  stones.

`dice.js`, `engine.js`, `settings.js`, the crits and most sets are copied unchanged into the
Foundry module, so a change here needs its copy refreshed. That copy lists its files in
`scripts/_dice-engine.mjs` (`DICE_SET_FILES`, `DICE_CRIT_FILES`); a set missing from that list
can't be thrown in Foundry.

## Rules

- **One engine.** Set and crit files import `../engine.js`. Every importer names the engine by the
  same bare URL, with no `?v=`, or the browser runs two copies with two registries. Static files
  without a version are always checked again with the server, so this is safe.
- **Only known files load.** Only keys in `SET_KEYS` and `CRIT_KEYS` are imported, and library URLs
  must be same-origin paths.
- **Two lists must match.** A new key goes in `engine.js` and in the rolls plugin's `model.go`,
  which is what the server accepts as a saved pick. `TestDiceKeysMatchEngine` checks them.
- **3D crits stay in 3D.** The camera never moves. Every piece is a mesh or depth-tested sprite at a
  real depth round the die; a painted picture lying on the table reads as flat. A hole in the table
  is `pit()`: walls, a floor and a depth-only sheet with the hole cut out, so nothing under the
  see-through table shows outside the opening. Keep pits shallow or the floor shifts off the rim.
  A die that is pulled stops short of every other die (`clearTo`). Additive layers never write the
  canvas's alpha (`ADD`). The key light casts shadows except at Basic quality.
- **Retired crits.** Thirty-five crits exist: God-light, Dragon's eye, Burning seal, Fey bloom, Dragon's
  hoard, Thunderstruck, Constellation, Geode, Dawn halo, the Wyrm, the Anvil, Hawking radiation, White hole,
  The blood crown, The bleeding, The armillary ward and The rune heart for a success; Rot, Grasping pit, Rift, Wilting garden, Broken table, From the void,
  Bound in chains, Candles snuffed, Void hunger, Silk, the Maelstrom, The hole gets out, The coffin, The night cloak,
  The gorgon's gaze, The blood eyes, The broken ward and The misfire for a fail. The three black hole
  crits (`crits/blackhole.js`) also drive the hole sealed in a Singularity die when they play on one. An old name
  in a saved pick or roll plays its nearest one
  (`CRIT_MOVED` here, `retiredCrits` in the rolls plugin; keep the two equal).
- **Shared objects.** Each throw has its own renderer, freed when the dice go. Anything several
  tables reuse is made with `share()`. `disposeStage` lets shared objects go once no table is
  left, because three.js ties each object to the renderer that drew it. The face-image cache keeps
  the 24 newest.
- A frame that throws ends the roll and clears the table.

## API

- `roll(groups, opts)` resolves `[{ label, values, crits }]` when the dice land, or at once for
  Calm, still and undrawn rolls. `onSettle(points)` fires at that moment; `onEnd()` fires when the
  dice have gone. It rejects only when a roll is refused (an unknown die, an impossible value) or
  `dice.js` can't load, where the stub gives up after 10 seconds.
- A die can carry its own `value`, `set`, `colour`, `succ`, `fail`, `crit` and `counts`.
- `opts.crits(group, values, index)` is the game system's crit rule. Without one, a natural 20 or 1
  on a d20 that counts is a crit.
- `opts.host` throws inside an element instead of over the page. With `opts.keep` the dice stay
  until the next roll there or `stop(host)`.
- `stop(host)` clears that host; `stop()` clears the page's table. Either also stops rolls that are
  still waiting for their files.
- `catalogue()` lists every set, colour and crit, and `defaults`, for pickers.
- `portrait({ set, colour, value, px })` gives a PNG data URL of one d20, drawn by the engine, so a
  picker shows the real die. All portraits share one small hidden table, one at a time, and are
  cached. It rejects without WebGL, or when a stone's picture doesn't arrive, and the caller draws
  a stand-in. The stub doesn't have it: call `catalogue()` first.

## Which look a roll gets

In order: the die's own fields, the roll's `opts`, `opts.table`, the page's `Chronicle.diceTable`,
then the defaults (Jewelled, onyx, God-light, Rift, quality Auto). A colour belongs to its set, so a
colour from the table is used only with the table's set. An empty or unknown name is the default.

`table.js` sets `Chronicle.diceTable` to this person's own dice, so shop, crafting and hero-builder
rolls that name no look pick them up. `crits: false` there means the person turned crit animations
off, and no die on the page plays one, nor a d10's small show (below). A roll from the Table carries
the dice the server settled for its roller and is thrown with `opts.table` set to those
(`Chronicle.rollDice.forRoll`), plus `crits: false` when this person turned them off. The rolls
plugin's `.ai.md` has the rest: who picks, what is stored and the routes.

## Crits in one throw

The grand plays on one crit die: a die that counts before one that doesn't, a success before a
failure, then the one nearest the middle. Other crits of the same kind echo just after the grand's
big moment. Crits of the other kind play their table's echo after the grand's peak.

**The advantage duel** (`crits/duel.js`) plays when a group holds exactly two d20s, one marked as
counting and higher than the other, and neither is a crit: the kept die beats the other down
(`duelOf` in `dice.js`, `playDuel` in `engine.js`). It follows the crit animations switch, is on no
picker, and is left out when no clear lane runs between the two dice. Rolls from Foundry mark the
kept die; Chronicle's own Table has no advantage roll yet.

## A d10's 10 and 1

Where two d10 are the main dice a real crit is rare, so the engine gives any d10 (not the
percentile tens die) that lands on its 10 a small flourish and on its 1 a small fumble, in every
game system. It is only for show: values, crit verdicts, the roll log and what Foundry sync sends
don't change, and no new field goes over the wire. `flourishes()` in `engine.js` decides it from
each die's sides, value and crit.

- **Flourish (10)**, about 0.9 s: the number burns a little brighter over its set's show, one soft
  ring of the set's burn colour spreads across the table, and a few motes rise.
- **Fumble (1)**, about 0.9 s: in place of the set's show the number dims from a dull ember to ash
  grey and stays so, the die gives a small heavy shudder that ends exactly at rest, and a low puff
  of dust settles round it.
- A die playing a crit or an echo plays that instead. At most four flourishes and four fumbles a
  throw, in the order the dice came to rest, 0.12 s apart; the rest show only their number.
- With a grand crit in the throw, a die within three die widths of the grand die shows only its
  number, and the others wait until the grand is past its height (an ash number starts at once,
  its shudder and dust wait).
- Off with "Crit animations: Off" (`E.roll`'s `flourish: false`, which `dice.js` passes from
  `critsOff`), under Calm (`still`) and with motion off. Basic quality plays it with fewer motes
  and less dust. A skip ends it at once with the dice at rest, and nothing is left on the table.

## Motion and skipping

- `html[data-motion]` (set by `theme.js`) decides how much moves. Under `calm` the dice are set down
  showing the decided face and fade in, with no throw and no crits.
- `off`, or the device's reduce-motion setting, draws nothing.
- A press on the page itself, or Escape, Space or Enter with no control focused, skips the
  animations: the dice stay 3 seconds with their numbers lit, and a second press clears them. A
  press on a link or control, typing and Tab leave the dice rolling (`meantForDice`).
- The canvas sits over the page at z-index 900, under menus and toasts, with `pointer-events: none`
  and `aria-hidden`.

## Quality

- Auto starts from the device's saved test result, or from hints: a software renderer or weak device
  is Basic, a phone is HD without the glow and contact shadows. When frames run long it drops one
  costly layer at a time.
- The test runs once per device, when the page is idle after the first throw. It is skipped where
  hints say Basic, and stops early at the second very slow frame.
- `{ capBasic: true }` holds a table to Basic for everyone.

## Stones

- `cut: { edge, corner }` grinds sharp facets round a flat table on each face (`cutBevel`). The
  physics keeps the plain solid.
- `see: 'crystal'` draws clear stone: a shader follows each ray through the die, from a small float
  texture of its planes (`crystalData`). It needs HD. Basic draws the same set as blended glass.
- `crystalInner` on a set, or `inner` on a colour, is GLSL for light inside the stone; `tex` is a
  painted picture it reads as `uCrTex`. Basic runs it once per pixel over a plain body
  (`crystalLite`). Each such colour is its own shader program.
- `room: 'night'` lights the stone in the dark, for one that carries its own light.
- `loadSets(keys, looks)` also waits for the pictures those looks need, for two seconds at most. A
  die drawn before its picture arrives shows a plain stone.
- A `setting` (`registerSetting`) builds metal and small stones over the die's corners and edges.
- Crystal stones and settings are lit by the jeweller's tents (`jewelEnv`): dark with bright
  softboxes for metal, white with black cards for stones. Other sets keep the studio.

The full list of a set's fields is in the comment above `registerSet` in `engine.js`.

## Used by the Dice tray

The Dice tray (rolls plugin) builds its own scene from parts the engine exports: `makeDie`,
`coloursOf`, `environment`, `highlight`, `clearHighlight`, `disposeDie`, `settleInside`, `libs`,
`libAllowed`, `shadowTex` and `STEP`. It imports the engine by the same bare URL.

## Changing the libraries, and tests

`make dice-vendor` rebuilds three.js and cannon-es at the versions pinned in `package.json`.

- `test/js/dice.test.mjs`: values, crit rules, looks, numbering, symmetry, landing and which d10s
  play the small show of a 10 or a 1.
- `test/js/dice_browser.test.mjs` (Chromium): loading, throw, skip, catalogue, every set, portraits,
  and the d10 show (which dice, the off switch, a crit, skip and stop leave nothing behind).
- `test/js/dice_crits_succ_browser.test.mjs` and `dice_crits_fail_browser.test.mjs`: every crit, in
  real time, so CI gives each its own runner.
- `test/e2e/table_dice.spec.mjs` and `dice_customize.spec.mjs`: My dice, the test throw and the Dice
  tab, against a stub of `Chronicle`.
