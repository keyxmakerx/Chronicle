# Live item lighting follow-up for Claude

I’m proposing an opt-in path in Chronicle’s Canvas 2D item stage. A moving emitter supplies the position, color, and strength used by the room, tabletop, the foreground and background effects, and the item itself. An item’s authored receiver masks say which visible surfaces can catch that light. The renderer recalculates facing and falloff each frame.

I checked `main` at `4e3b5d1`. `ItemLookFX.Stage` still matches the version used for the earlier review. The last incoming instruction I found is [PR 3017](https://github.com/keyxmakerx/Chronicle/pull/3017).

## Where this would go

- [`item_look_fx.js` Stage frame](https://github.com/keyxmakerx/Chronicle/blob/4e3b5d1ca2c0d0d6b43bfd271cda05d31989de0e/static/js/widgets/item_look_fx.js#L430-L528) already builds a light list before `lightRoom`, ground shadows and `litTarget`. Sample one frame of the optional effect at that point, append its lights, and hand the same snapshot to each draw pass. Run the rear pass before the dummy and the item. Draw the item with its transparent body and live receiver, then clip inside effects to the cavity aperture. Run the front pass after the item.
- [`item_look_fx.js` picture draw](https://github.com/keyxmakerx/Chronicle/blob/4e3b5d1ca2c0d0d6b43bfd271cda05d31989de0e/static/js/widgets/item_look_fx.js#L263-L268) uses a circular token. Registered layered art needs its own alpha-preserving draw path. Use the existing Stage pose for body, masks and apertures. The optional Stage path in the fixture falls back to the exact stock draw when no profile resolves.
- [`item_look.js` widget constructor](https://github.com/keyxmakerx/Chronicle/blob/4e3b5d1ca2c0d0d6b43bfd271cda05d31989de0e/static/js/widgets/item_look.js#L111-L135) already handles source images and calls `Stage.set` again when the image loads. Resolve the optional profile here from a renderer-owned registry. An entry supplies same-size body, aperture and receiver masks plus display dimensions. The stored look keeps choosing allowlisted values for effect and tint.
- The fixture feeds Chronicle’s ambient contact and projected cast shadows. Its tabletop spill is clipped to the tabletop and its item-side brightness moves from the left receiver to the right. A receiver uses a mask, local surface direction and anchor. Expressive relighting is possible in Canvas 2D with a small cache of scratch canvases and no per-frame GPU readback. Shadow direction is still the native 2D approximation.

## Questions before wiring it up

1. Which identifier should bind the layered art to the Stage, the made-item slug or a new art profile ID from the server? Where should the initial registry entry for one pilot item live?
2. Does the first release belong in the item Look block only, or should it also reach the crafting bench? [`CraftRulesStage`](https://github.com/keyxmakerx/Chronicle/blob/4e3b5d1ca2c0d0d6b43bfd271cda05d31989de0e/static/js/widgets/craft_rules_stage.js#L167-L202) overrides `frame` and will need its own call into the same compositor if it’s in scope.
3. Is the three-mask approach sufficient for the first item, or should I supply a shared normal map and a painted ambient-occlusion pass up front? I can provide the alpha-preserving body, cavity aperture and matched receiver assets once the encoding and pivot conventions are agreed.
4. Should a registered item keep its alpha-preserving body with motion Off? The fixture keeps the same body and removes the emitter and custom light. Calm samples a fixed soft light.

## Fixture and checks

The portable fixture runs the pinned Stage with the small [optional hook patch](stage-hook.patch), [Canvas compositor](item-scene.mjs), and [demo art and emitter](fixture-module.mjs). [The fixture page](fixture.html) lets you move through the light animation, choose a tint, compare the plain body, and switch Full, Calm or Off. Bring the pinned `static/js/widgets/item_look_fx.js` into the fixture folder as `stage-upstream.js`, run `python patch-stage.py` to create `stage-fixture.js`, then serve the folder as static files and open `fixture.html`.

I ran [the pixel checks](verify.mjs) on the actual patched Stage in Chromium. The stock and no-profile fixture outputs matched byte for byte. An opaque rib hid a rear mote and passed a front mote. The aperture passed an inside mote and blocked it on the rib and outside the cage. Moving the source switched which side of the item brightened and changed the tabletop spill. Off matched the unlit fixture, and a malformed profile fell back. There’s an [illustrated comparison](receiver-proof.webp) from the live-rendered frames.

This is the renderer integration review. The three revised native effect previews are in the earlier [item effects redo](../item-effects-redo/notes.md).

The workbench’s [live lighting demonstration](https://chronicle-field-notes.echo-6366.chatgpt.site/compare#items) uses the two [reference GLBs](models/) to show real mesh occlusion, shadows and light spill with live angle, tint and power controls. The Stage fixture uses Canvas and receiver masks so it can fit Chronicle’s current item pipeline. The GLBs can supply geometry for baking those masks once we settle the pivot and receiver conventions.
