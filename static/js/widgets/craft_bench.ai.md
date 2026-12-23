# craft_bench: the crafting bench and how to build one

`data-widget="craft_bench"` mounts a lit workbench where a player makes
something one step at a time. The steps grade into a Draw Steel project roll.
Build mode is the same scene with an editor round it, for a Director arranging
the room.

Two pages mount it:

- The crafting app (`internal/plugins/crafting`) uses build mode on a
  Director's stored bench, and play mode from the Projects block, where the
  server makes the roll.
- The admin Design Lab (`/admin/design-lab`) runs demo data and saves nothing.

## The parts

The widget loads on sight (`coreWidgets` in `internal/app/routes.go`): the sky
scripts, `craft_pictures.js`, then the files below with `craft_bench.js` last.

| File | Owns | Global |
|---|---|---|
| `craft_scene.js` | Play: steps, grading, the roll, hover cards, right-click menu, particles, sound | `CraftScene` |
| `craft_desk.js` | A skin: the candlelit desk | `CraftDesk` |
| `craft_journal.js` | A skin: the crafter's paper journal | `CraftJournal` |
| `craft_bench_editor.js` | Build mode, for any skin that fills in the editor tables below | `CraftBenchEditor` |
| `craft_moments.js` | Short scenes outside a recipe's steps: an experiment, breaking an item down, a hand on another hero's project. They show a result the server already gave | `CraftMoments` |
| `craft_bench.js` | The glue: attributes, the injected CSS, handing each part its data | registers `craft_bench` |

Every skin plays the same rules, so a new look (a forge, a ritual circle) is a
new skin, never a new engine. The CSS lives in `craft_bench.js` and is injected
at mount, so Tailwind's purge never sees it.

### The pictures

These load wherever crafted things are drawn (the Crafting block, the hero's
pack and bench, the shop room), not only with the bench.

| File | Draws | Keys match |
|---|---|---|
| `craft_pictures.js` (`CraftPictures`) | Material pictures, one per key, over one tint. `{style: 'ink'}` is the pen sketch the paper looks use; `small: true` is its bolder shelf size | `Pictures` in the crafting plugin's `library.go` |
| `craft_results.js` (`CraftResults`) | Made things: a result shape in its materials' tints, with one material's picture on it | `result_look.go` in the crafting plugin |
| `craft_results_real.js` | The lifelike style of those shapes | |
| `made_items.js` (`MadeItems`) | The Dark painted items, prerendered (`tools/made-items`) and recoloured in the browser. Sizes `s`, `l` and `shelf` | `internal/madeitems` |

- The painted style is the default. The lifelike one is the default where
  `made_items.js` is not loaded. `<html data-craft-art="lifelike">` or
  `"illustrated"` (Customize › Character sheets › Made items) or `opts.style`
  picks another.
- Every look is cleaned before it is drawn, because the markup goes in as HTML:
  only a known shape, `#rrggbb` colours and a known picture key pass.
- Only tints and picture keys go in, never item names or ids. A picture must
  not tell a player what a project took.
- Pictures move only while pointed at, focused or held, or where one item is
  shown large. They never move under Calm, Off or reduced motion.

`craft_moment_look.js` is a separate widget (`craft_moment_look`): it plays a
roll's moment, as the Director dressed it in How it looks, over the Projects
block's result. See `craft_rules.ai.md`.

## Mounting it

| Attribute | Value |
|---|---|
| `data-mode` | `play` (default) or `build` |
| `data-skin` | `desk` (default) or `journal` |
| `data-thumbs` | Folder of tray pictures: `/static/img/crafting/desk/` or `/static/img/crafting/journal/` |
| `data-campaign-id`, `data-calendar-id` | The window's sky. Without both it shows the demo calendar |

The Design Lab passes `?campaign_id=<id>&calendar_id=<id>` through to the last
two.

The crafting app sets `el._craftApp` before mounting. With no recipes in it,
the bench plays the demo's.

| Mode | `_craftApp` |
|---|---|
| Build | `{state, recipes, items, recipe, status, onChange}` |
| Play | `{state, recipes, items, recipe, settings, onWorked}` |
| Play a moment | the same with `moment` (`CraftMoments.play`'s options), and no steps to work |

- `state` is the saved arrangement, `{look, pieces}`, as the editor's
  `state()` returns it, or null for a fresh room. Play lays it out with
  `CraftBenchEditor.arrange(skin, svg, state)`.
- `settings` are the campaign's `difficulty`, `bane` and `skip`.
- `onChange(state)` hears every edit. The editor stores nothing itself.
- `status` is the bar's line; `ed.status(text)` rewrites it.

## The engine

`CraftScene.mount(el, skin, {recipes, items, recipe, settings, onWorked, moment})`
returns `{reset, cue, settings, apply, sound, skip, retry, on, state, stage, svg, skin, rerender, destroy}`.
`cue` is what `CraftMoments.play` takes.

- **Recipes and items come from anyone**, a Director or their AI. The engine
  cleans them (`rules.cleanRecipes`, `rules.cleanItems`): strings, clamped
  numbers, real hex colours. Escape every text that reaches `innerHTML`.
- **Steps**: `add` (`to: 'mortar'|'flask'`; anything else means the mortar),
  `grind` (`turns` 1-8), `tip`, `pour` (`item`), `simmer` (`secs` 2-20),
  `strike` (`n` 1-6). Unknown kinds and missing ingredients are dropped.
  `pour`, `simmer` and `strike` are graded perfect, good or miss.
- **The verdict follows Draw Steel.** No misses and at least one perfect is an
  edge (+2). Two or more misses are a bane (-2) only when `settings.bane` is
  on. Anything else is a plain roll, and so is skipping the steps (allowed when
  `settings.skip` is on).
- **A host can make the roll.** With `onWorked`, the roll button calls
  `onWorked(work, verdict)` and the scene waits in the `worked` phase. `work`
  is `clean`, `botched`, `steady` or `skipped`; `botched` means two misses
  whether or not the campaign gives banes. `retry()` offers the roll again when
  the host could not make it. Without `onWorked` the scene rolls for itself.
- **Ids are scoped per scene.** Every id a skin draws, and every `url(#…)` and
  `href="#…"`, is prefixed per mount (`rules.scoper`), so two benches on a page
  never share a gradient or filter. A skin writes plain ids.
- **One frame loop per scene**, stopped while it is off screen or the tab is
  hidden. Set timers with `later()`, so they die with the scene. Calm is read
  per mount: tweens finish at once and shakes are skipped.
- **A Director's actions are data, never code.** A right-click action is
  `[label, name]` (the skin's own, run by `skin.act`) or
  `{label, fx, sound, say}`. `fx` is one of `CraftScene.effects` (`shake`,
  `sparkle`, `smoke`, `glow`) or `b:<name>` for a skin's built-in action;
  `sound` is one of `CraftScene.sounds`; `say` is a line shown over the piece.

## What a skin provides

`CraftDesk.create(opts)` is the model; a new skin copies its shape.

| Member | Used by | What it is |
|---|---|---|
| `label` | engine | The scene's accessible name |
| `layout` | engine | Where the flask, mortar, ingredient slots and gauges sit, in the 1200×700 viewBox |
| `defs()`, `background()`, `foreground()`, `shade()` | engine | SVG strings for the scene's layers |
| `art.{burner, flask, mortar, pestle, item, bottle, gaugeFrame, barFrame}` | engine | The tools and ingredients |
| `book(state)` | engine | The recipe book's pages, redrawn as the steps go |
| `fx.{drop, fizz, dust, steam, spark, smoke, bubbles, success}` | engine | Particle bursts |
| `ambient(P, dt, state, clock)`, `light(clock, state, svg)` | engine | Per-frame ambiance and the flicker |
| `info`, `act(target, name)` | engine | Each piece's hover name, lines and actions, and the skin's own actions |
| `bind({scope, id, calm})` | engine | Called once at mount with the scene's id scoper |
| `sound` | engine | Which ambient sound set to play |
| `destroy()` | engine | Releases the sky and any object URLs |
| `mounted(api)` | engine | Optional. Called once the elements exist, before the first recipe. `api` is `{P, svg, stage, root, calm, state, tween, later, say, sfx, rain, rerender}` |
| `down`, `move`, `up` `(e, pt)` | engine | Optional. The skin sees the pointer first and returns true when it took it |
| `itemSpot(key, i)` | engine | Optional. Where an ingredient waits |
| `onReset(S)`, `onStep`, `onFeedback(grade, x, y, S)` | engine | Optional hooks: a recipe is set up, a step starts, a moment is graded |
| `onDone(S, fin)` | engine | Optional. Returning true means the skin finishes in its own time and calls `fin()` |
| `turnTo(go)` | engine | Optional. Animates a change of recipe and calls `go()` when the new one should appear |
| `opts`, `setOpt(key, value)` | editor | The room's settings and the way to change one |
| `choices`, `tabs`, `looks`, `look(id)` | editor | The tray: each setting's values, their tabs, and whole-room presets |
| `pieces` | editor | Each piece: `kind`, `sel` (its SVG selector), `lock` (why it stays put), `fixed` (actions it always has), `uses`, `light`, `kit` |
| `kit`, `builtins`, `glows` | editor | Optional decor to add, the skin's actions offered for `b:`, and the glows that follow a dragged light |
| `thumb(key, value)` | editor | The URL of a tray picture |

The skin dispatches `craft:redrawn` on the scene's `<svg>` after it redraws the
room, so the editor can find its pieces again and a saved arrangement is put
back.

## The journal

`CraftJournal.create(opts)` takes the desk's `sky`, `thumbs` and `info`, plus
`look`, a saved set of its choices. What differs from the desk:

- **The page is baked as one picture** (`data-bake="page"`), a standalone SVG
  document, so it carries no fonts or CSS variables. Ink, washes and moving
  parts are live over it, coloured by CSS variables on the stage. Paper,
  binding, wear and wax colour bake again; ink and hand don't.
- **Light is one plain see-through canvas** over the scene, not a blend mode
  (see the quality bar).
- **Writing**: new text on the page goes through `wr()` or `wtext()`, which the
  quill reveals. Under Calm it is simply there.
- **The calendar is read as players see it** (`?audience=players`; a moon with
  `hidden_from_players` shows only if it is `revealed_only` and has been
  revealed). It is a player's book, so a Director previewing it must see no
  secret moon.
- **Fonts** are self-hosted: Kalam and IM Fell from `static/fonts/customize/`,
  the other hands from `static/fonts/crafting/`.
- Its CSS is `JOURNAL_CSS` in `craft_bench.js`, every rule under `.crj`.

## The quality bar

A new skin meets this before it ships.

- **One light.** Every highlight faces it, every shadow runs away from it, and
  it falls off into the room's ambient colour.
- **No point lights.** `fePointLight` and `feSpotLight` overflow on many phone
  GPUs, and the lit layer renders black or as grey stripes. Use
  `feDistantLight` and draw the falloff as a radial gradient. Keep the lighting
  colour at half strength and double it afterwards, so nothing clips inside the
  filter. The desk's `sun`, `fall`, `half` and `sheen` do this, and
  `craft_bench_browser.test.mjs` fails if a point light appears.
- **Bake the expensive layers.** Light them with SVG filters once, then replace
  them with images (`[data-bake]`), so a frame costs only the moving parts. A
  setting that changes the light bakes again.
- **No blend modes over the whole scene.** A stage-sized `mix-blend-mode` makes
  the browser composite the scene twice every frame, and costs about a third of
  the frame rate. Blend inside a baked picture, or draw a see-through layer.
- **The window is the calendar's sky** (`SkyPane.Scene`), painted from the
  scene's frame loop so it stops with it. A device too slow for the painted sky
  falls back to the basic one.
- **Targets are what the hint names.** When it says "click the flask", anywhere
  on the flask counts (`onTarget`).
- **Phones**: the scene keeps its 12:7 shape, and under 720px the build card
  drops below it.

## Tray pictures

Each tray picture is cut from the real scene with one choice made. Redraw them
after changing how a skin draws:

```
node tools/craft-thumbs.mjs                  # every desk picture
node tools/craft-thumbs.mjs cat look         # only the renders that cut those
node tools/craft-thumbs.mjs --skin=journal   # the journal's pictures
```

It needs playwright-core and Chromium, like the browser tests, and writes to
`static/img/crafting/<skin>/`. The browser test fails when a choice has no
picture.
