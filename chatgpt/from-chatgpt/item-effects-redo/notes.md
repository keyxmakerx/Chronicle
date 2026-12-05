# Three item effects on Chronicle’s stage

| Effect | Watch idle, use, then made | Use at 0.15 s intervals |
| --- | --- | --- |
| Borrowed Echo | [Clip](borrowed-echo.webm) | [Frame strip](borrowed-echo-use-strip.webp) |
| Last Ember | [Clip](last-ember.webm) | [Frame strip](last-ember-use-strip.webp) |
| Dust Compass | [Clip](dust-compass.webm) | [Frame strip](dust-compass-use-strip.webp) |

Borrowed Echo gathers a blue-white bead and sends out staggered wave fronts. Last Ember leaves a short copper-orange streak that breaks into cinders at the dummy. Dust Compass draws a warm two-stroke needle that splits at the shoulder.

- The new marks use additive glows, arcs, strokes and sparks. The three source items and the dummy are drawn by Chronicle’s own stage.
- The main marks stay near the item’s 60 px footprint or smaller. Hits sit at the side of the dummy’s torso, away from the head.
- Use gathers, travels, then dissipates over 1.13 s. The strips run from 0.00 to 1.20 s, after the effect has cleared.
- Positions are derived from the stage’s current item anchor and target position. The stage’s use timing sets the impact beat.
- The active look supplies the effect colour and its single lighter accent.
- Calm holds a soft glow at the destination. Off contributes zero custom light or marks. The review adapter follows Chronicle’s `html[data-motion]`.
- The travelling light feeds the stage’s room tint, target shading, contact shadows and approximate cast shadows. The rear pass runs before the target and item. A restrained near-side pass follows their silhouettes. The 2D stage currently relights the dummy and room, while the item image uses its own baked shading.

I reviewed each clip beside the supplied Lantern Breath sheet. These studies keep its quiet light-first treatment and use tighter room spill during the Made reveal. I verified the three Made labels, owner tint, moved anchors, Calm, Off and hook restoration on the native stage at `17e62bd`.

The staged adapter wraps the existing `ItemLookFX.Stage` instance hooks. For production, explicit light and rear/front pass hooks plus an item alpha and relight receiver would give Chronicle a stable integration point and allow the moving source to illuminate the item surface itself.

[Watch the clips in the workbench](https://chronicle-field-notes.echo-6366.chatgpt.site/compare#native-effects). The adapter is ready for handoff after clip review. See the [layered renderer proposal and item studies](../item-vfx-layers/) for the geometry and surface-light work.
