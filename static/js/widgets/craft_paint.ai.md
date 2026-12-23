# craft_paint: painted crafting benches

`data-widget="craft_paint"` mounts a crafting room painted on a canvas, with
lighting effects at the level the device can hold. The forge is the only scene.
The admin Design Lab (`/admin/design-lab`) is the only page that mounts it. It
plays no recipe: the play rules are in `CraftScene` (`craft_bench.ai.md`), and
no bench skin uses a painted scene.

## The parts

Loaded on sight after the sky scripts (`coreWidgets` in
`internal/app/routes.go`), in this order:

| File | Owns | Global |
|---|---|---|
| `craft_paint.js` | The toolkit every scene shares: seeded noise, baked textures, light, grain, particles, the baked fire, and `define(name, make)` | `CraftPaint` |
| `craft_paint_forge.js` | The forge scene | `CraftPaint.scenes.forge` |
| `craft_paint_stage.js` | Runs a scene: effect levels, stepping down, one stage at a time, the window's sky, the Design Lab controls, the widget glue | `CraftStage`, registers `craft_paint` |

The graphics-card level paints on the page's one WebGL2 context, `SharedGL`
(`gl_shared.js`, one of the sky scripts). The skies use the same context and the
same slow-device verdict, so a page never holds two contexts.

## Effect levels

| Level | What it adds over the scene |
|---|---|
| `gpu` (Graphics card) | One shader pass: heat haze, shockwaves, colour fringes, bloom, rays. The window shows the painted sky |
| `canvas` (Canvas glow) | Bloom from a small blurred copy, rays, a streak on each blow |
| `basic` (Plain canvas) | Nothing: the scene alone, with its baked fire and light |
| `still` (Still frame) | One frame and a Play button |

- **Start**: `gpu`. It starts at `canvas` with 4 GB of memory or less, 4 cores
  or fewer, data saver on, no shared context, or a page already found slow
  (`SharedGL.isSlow()`).
- **Step down**: after 30 warm-up frames, an average slower than 24 ms for
  about two seconds drops one level (`governor()`). Reaching `still` pauses
  with "Paused to keep this page smooth. Play anyway", which runs `basic` and
  stops judging.
- **One verdict**: leaving `gpu` for slowness calls `SharedGL.markSlow()`, which
  turns the skies basic for the session. A sky that marks the device slow also
  moves an adjusting stage off `gpu`. The Design Lab's pretend-slow switch never
  marks the page.
- **A lost context or a blank first copy** moves the stage to `canvas`. It must
  never show a black box.

## Motion and the page

- Only one stage animates at a time; Play on another pauses the first. A stage
  leaving the view pauses, and the first one still in view takes over. The
  pause button pauses until Play.
- A hidden tab draws nothing.
- Calm (reduce-motion, `data-motion="calm"`, `data-view-motion="calm"`,
  `data-cz-reduce`) waits for Play. Off (`data-motion="off"`) shows the still
  frame with no Play button.
- Clicking a playing scene calls its `poke`; it never pauses.

## The window's sky

With `data-campaign-id` and `data-calendar-id`, the window shows that calendar's
sky **as players see it**: the calendar and its weather are read with
`?audience=players`, and hidden moons are dropped. Without them it shows a demo
calendar. It repaints 10 times a second and its light tints the room.

## Mount

```html
<div data-widget="craft_paint" data-scene="forge" data-name="the forge"
     data-campaign-id="…" data-calendar-id="…"></div>
```

| Attribute | Description |
|---|---|
| `data-scene` | A `CraftPaint.scenes` name; `forge` by default |
| `data-name` | Said on the Play and pause buttons ("Play the forge") |
| `data-level` | Hold one level (`gpu`, `canvas`, `basic`, `still`); left out means adjust |
| `data-lab` | Show the level picker, pretend-slow switch and readout |
| `data-campaign-id`, `data-calendar-id` | The window's calendar |

`host._paint` is the handle: `level()`, `setLevel(name | 'auto')`, `running()`,
`play()`, `pause()`, `poke()`, `steps()`, `destroy()`.

## A new scene

`CraftPaint.define('name', function (g, canvas) { … return v; })`. `g` is a 2D
context already scaled to the logical size, 640x360. The scene object:

| Field | Set by | Meaning |
|---|---|---|
| `frame(t, dt)` | scene | Draw one frame at time `t` |
| `look` | scene | Where the effects aim: `window` `[x, y, w, h]` for the sky, `hit` `[x, y]` for the shockwave, `light` `[x, y]` for the rays, `haze` up to two `[x0, y0, x1, y1]` boxes |
| `label` | scene | The canvas's accessible name |
| `poke()` | scene | What a click does |
| `hits` | scene | A counter bumped on each blow; the levels flash when it changes |
| `rich` | stage | True on `gpu` and `canvas`: draw the costlier extras |
| `sky`, `skyLight` | stage | The window's sky canvas and its light colour, set before each frame |

- Every level draws the scene's own fire and light, so a scene must look
  finished on `basic`.
- A scene never draws its canvas onto itself in a loop, because each call copies
  the whole canvas (tens of milliseconds a frame without a graphics card). Copy
  the region once a frame into a small canvas and draw the strips from that, as
  the forge's `shimmer` does.
