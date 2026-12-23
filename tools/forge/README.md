# The forge: the effects engine's asset maker

Tools for making and checking an effect: record it frame by frame, bake a
simulation into a plate, pack item pictures for lighting, and measure what a
still picture cannot show. The engine is `static/js/fx/` (guide:
`static/js/fx/fx.ai.md`); the `effects-forge` skill is the order to work in.

Needs node with Playwright's Chromium, and python3 with numpy and Pillow.
Chromium here draws in software, so what is recorded is exact but says
nothing about speed on a real device.

## The lab (`lab/`)

`lab/index.html?demo=<name>` shows one recipe on a 960 by 540 stage. Add
`&play=1` to watch it against the clock. Each recipe is one file beside the
page. The lab plays no sound.

| `demo` | What it shows |
|---|---|
| `live`, `fluid`, `plates` | Fire three ways: a live recipe, the fluid, a baked plate (`&atlas=plates/<name>` for another plate) |
| `heal` | A healing spell |
| `cues` | Hit, heal, crit and miss, each picked by a rule |
| `shelf` | Items lit by a lamp |
| `weight` | Falling coins |
| `change` | Scene changes |
| `spells` | Six shapes in four elements: `&look=matter\|light\|sigil\|mix`, and one spell alone with `&shape=bolt\|beam\|cone\|ring\|burst\|aura&el=fire\|frost\|lightning\|shadow` |

`lab/bake.html` runs the fluid far finer than a device could, for baking.
`lab/finish_pass.js` puts the finish over a picture another script drew; no
demo shows it.

`lab/cutscene/index.html?scene=<name>&fx=off|redraw` plays a scene through
Chronicle's real scene engine (`hearth`, `fog`, `rain`, `storm`, and the scene
changes `burn`, `spill`, `sweep`). `fx=off` is the scene engine alone, and
`&reduced=1` plays it with reduced motion. Record it with `--clock`.

## Record: `forge.cjs`

    node tools/forge/forge.cjs frames "tools/forge/lab/index.html?demo=heal" --n 126 --fps 30 --out out/heal

Steps a page one frame at a time and saves each as a PNG, so the result does
not depend on how fast this machine draws. The page is a path inside the
repository (served from here for the run) or a full address. Git does not
ignore `out/` at the repository root, so do not commit it.

| Switch | What it does |
|---|---|
| `--n`, `--fps`, `--w`, `--h`, `--out` | How many frames, at what rate and size, into which folder |
| `--from N`, `--every N` | Save from frame N, and only every Nth frame (earlier frames are still drawn) |
| `--jump` | Draw only the saved frames. Only for a recipe that keeps nothing between frames |
| `--canvas` | Save the canvas pixels alone, with their alpha, instead of a screenshot |
| `--warm N` | Start N frames before zero |
| `--clock` | For a page with no `window.FORGE`: step the browser's own clock one frame at a time |
| `--clip "#sel"` | Screenshot one element |
| `--pointer x0,y0,x1,y1,f0,f1` | Sweep the pointer across the clip between two frames (positions from 0 to 1) |
| `--click f:selector` | Press something at frame f; several are separated by `;` |
| `--root DIR` | Serve the page from another folder instead of this repository |

A page is steppable when it sets `window.FORGE = { ready, frame(i, fps) }`.

## Bake a plate: `lab/bake.html` and `pack.py`

    node tools/forge/forge.cjs frames "tools/forge/lab/bake.html?cool=0.78&lift=2.3&width=0.36" --n 108 --fps 15 --w 1024 --h 512 --canvas --from 60 --out out/bake
    python3 tools/forge/pack.py out/bake tools/forge/lab/plates/fire --keep 36 --fade 12 --cols 6 --cell 256 --fps 15

Each baked frame holds heat and smoke on the left and movement on the right,
not a picture. `pack.py` cross-fades the tail into the head so the loop has
no seam, shrinks every frame and lays them in a grid: `<out>.webp` and
`<out>.json`. It also writes a lossless `<out>.png` that nothing loads; leave
it out of the commit. The plate player (`lab/plates.js`) colours the plate and
blends between frames along the saved movement.

## Pack items for lighting: `lit_atlas.py`

    cd tools/made-items && mkdir -p out/lit && node jobs.js lit out/jl.json potion skull orb && node render.js out/jl.json
    cd ../.. && python3 tools/forge/lit_atlas.py tools/made-items/out/lit tools/forge/lab/lit/shelf potion skull orb

`render.js` needs the bundle `tools/made-items/dist/set.js`, which that
folder's `build.sh` makes first. The `lit` jobs render each item twice with no
table under it: its colours, and the way each surface faces. `lit_atlas.py` stands every item on the same
base line and writes one sheet, colour over directions, for `lab/shelf.js`.

## Check: `check.py`

    python3 tools/forge/check.py out/heal --fps 30 --loop --sheet out/heal.png

| Number | Meaning | Pass |
|---|---|---|
| `flashes_per_second` | The most light-dark-light swings any large part of the picture makes in a second | 3 or fewer (`flash_ok`) |
| `seam` | For a loop, the last frame against the first, compared with a normal step | under 1.5 |
| `blown` | Share of the picture burnt out to pure white | under 0.02 |
| `detail` | Share of the picture that holds fine structure | higher than what it replaces |
| `motion` | Average change from one frame to the next | not zero |
| `mean_light` | Average brightness over the clip | for comparing two versions |

The flash count is an estimate: it follows the picture in large parts, the
way the guideline defines a flash, and can miss a small or very brief one.
`--region x0,y0,x1,y1` limits `detail` to part of the picture. `--sheet`
writes a contact sheet: always open it and look.
