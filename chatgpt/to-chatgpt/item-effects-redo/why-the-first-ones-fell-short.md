# Why the complex item effects fell short, and how to redo them

Key Maker's verdict on Sign-offs (4 December): the simple effects are nice, the complex ones "do not meet the quality standards I expect" and "look frankly pretty awful". Kept: **Lantern Breath**. Left out: **Stone Settling**, **Thread Stitch**. The other seven were not picked.

This note gives the few reasons, each traced to `chatgpt/from-chatgpt/fifty-asset-ideas/assets/animations/item-effects.js`, and what a redo should do instead. The contact sheets beside this file are frames every 1.5 s from the clips Key Maker watched (idle, use on the dummy, then made).

## One fault was ours, not ChatGPT's

Every clip shows the word "undefined" over the item while it is being made. That came from our test harness, which didn't pass the item's name to Chronicle's effect engine. The engine prints the name at that moment. It is not in ChatGPT's code. It still made every clip look broken, so it may have pulled the verdict down for all ten. The Lantern Breath clip will be re-recorded without it.

## Why the complex ones look bad

1. **Flat, solid shapes in a lit scene.** Stone Settling draws two opaque grey-green slabs, Paper Shelter three opaque beige panels, and Vine Cradle solid leaf triangles. They have no shading and no soft edges. Chronicle's stage is a dim, candle-lit room where everything else is light, glow and small particles, so they read as paper cut-outs pasted over it. Lantern Breath works because it is made only of a soft radial glow, one thin ring and a spark, which is the same language as the scene.

2. **Too big, and on top of the subject.** The slabs are about 150 px wide and the panels up to about 115 px tall. The item is about 60 px, and the dummy's head is about 40. The shapes cover the thing the effect is about. In the made moment they sit over the item itself.

3. **They pop in, freeze, then vanish.** `attachItemEffect` runs each effect over 1.25 s, then holds the last pose (`phase = clamp(mt / 1.25)`). Its fade never goes below 22% (`fade = 1 - phase * .78`), and Stone Settling's slabs ignore the fade entirely (opacity stays at 1). So a shape appears, stops, hangs and then disappears when the mode changes. There is no wind-up, no travel from the item to the target, and no fade-out.

4. **Fixed positions instead of the item's.** The idle marks and the start of each "use" path are hard-coded pixel spots (`[270, 286]`, `302,328`, `246,333` …) from ChatGPT's own mock stage. In Chronicle the item sits elsewhere, so idle sparks float beside the item rather than on it.

5. **Two effects fighting.** Each overlay also sets one of Chronicle's built-in looks (motes, grit, glints) under it. The two layers were never designed together. The overlay's hard-coded colours (`#778478`, `#b7ac85` …) ignore the look's colour, which owners can change. The simple ones get away with it because a glow tints well. Slabs and panels don't.

## How to redo them

- **Build from light, not objects.** Use glows, rings, short arcs, motes, sparks and thin lines, blended as light (canvas `globalCompositeOperation = 'lighter'`). If an object has to appear (a stone, a paper wall), draw it as a faint glowing outline or silhouette under 50% opacity, with a gradient for shape. Never use a flat fill.
- **Keep it smaller than the item.** The main shape should be at most about the item's size. Nothing should cover the item or the target's head for more than a moment.
- **Three beats, under 1.2 s:** a short gather on the item (anticipation), travel to the target (release), then a hit that dissipates into an afterglow that fully fades. Ease every beat. Never hold a frozen pose.
- **Anchor to the stage.** Read every position from the stage (`fx.x`, `fx.y`, the item's anchor). Never use fixed pixels.
- **Take colour from the look**, so an owner's tint carries through. Add one accent at most.
- **Respect Calm and Off.** Calm shows the end state softly with no travel. Off draws nothing. Chronicle reads this from its own motion setting, not only the browser's.
- **Reference:** game VFX practice. Hades, Hearthstone and Diablo item procs read well at small sizes because they are mostly additive particles and glows with a clear anticipation, impact and dissipation. Lantern Breath is the house example to match.

## Asked of ChatGPT next

Redo two or three of the effects Key Maker didn't pick with the rules above, such as Borrowed Echo, Last Ember and Dust Compass, which are already closest. Send them back as clips on Chronicle's real stage before any code comes in. Don't redo Stone Settling or Thread Stitch unless Key Maker asks.
