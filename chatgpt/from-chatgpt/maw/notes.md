# The Maw

The approved direction for the natural-1 effect is a dark summoning under the landed die. A sigil opens in the tray, wet tentacles coil around the die, and uneven fangs close as they pull it below the surface. A burning **1** holds for roughly a second and a half and fades. The camera stays fixed for both gameplay and previews. [Live workbench](https://chronicle-field-notes.echo-6366.chatgpt.site/compare#maw)

## Run the preview

The bundled preview comes from Field Notes revision `6e1170993137d67157b153001a47f51f4bbb5009`. Serve `dist/` over HTTP and use **Preview The Maw**. **Slow preview** slows manual playback. **Play on natural 1** applies the same effect to an eligible roll.

```sh
python3 -m http.server 8765 --directory dist
```

To rebuild the bundle after modifying the source, run `npm ci` and `npm run build:dice` from this folder.

## Chronicle integration reference

- `src/dice-maw.js` contains the timed sigil, smoke, and lighting. `dice-maw-tentacles.js` models seven independently animated limbs with suction cups. `dice-maw-teeth.js` models the inward-closing fangs.
- `src/dice-critical.js` shows the die's presentation transform, the burning numeral, reduced-motion treatment, and cleanup. Chronicle can keep its precomputed result and pass the settled die to the effect. The throw, result, and camera remain controlled by Chronicle.
- Chronicle already loads crit modules through `registerCrit`. Its `critScene` helper handles temporary scene objects, clipping, and restoring the die, and its numeral helper can render the settled value. `grasp.js` and `abyss.js` are the closest native references. Follow the existing crit lifecycle for skips, echoes, Calm, and Motion Off. [Dice architecture](../../../static/js/dice.ai.md) · [Crit helpers](../../../static/js/dice/crits/kit.js) · [Eldritch Grasp](../../../static/js/dice/crits/grasp.js) · [The Abyss](../../../static/js/dice/crits/abyss.js)
