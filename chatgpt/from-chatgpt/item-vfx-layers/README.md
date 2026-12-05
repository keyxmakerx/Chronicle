# Item effects with geometry

The new workbench items, Ember Beacon and Moonwell Prism, are rendered with their effects inside a 3D scene. The motes can pass behind objects and reappear in front. The lights follow the motes, reflect on the metal and illuminate the tabletop. The transparent body PNGs are separate downloads for item art.

## What exists today

- Chronicle already puts a soft local glow behind the item. It also approximates contact and cast shadows and tints the room and dummy. [Stage frame](https://github.com/keyxmakerx/Chronicle/blob/17e62bd5d7fd215c98ca0361435a4a802f254c66/static/js/widgets/item_look_fx.js#L430-L475) · [Shadow functions](https://github.com/keyxmakerx/Chronicle/blob/17e62bd5d7fd215c98ca0361435a4a802f254c66/static/js/widgets/item_look_fx.js#L309-L329)
- The native particles, rings and `onTick` extensions currently paint after the subject. My old extension also painted flat overlays in `onTick`, which caused clipping problems regardless of the native stage. [Stage particle order](https://github.com/keyxmakerx/Chronicle/blob/17e62bd5d7fd215c98ca0361435a4a802f254c66/static/js/widgets/item_look_fx.js#L505-L528)
- `thing.kind === 'picture'` clips images into a circular token. Room lighting uses the backdrop canvas, while the target has its own silhouette-clipped relight canvas. Neither pass relights the item image using its geometry. [Picture path](https://github.com/keyxmakerx/Chronicle/blob/17e62bd5d7fd215c98ca0361435a4a802f254c66/static/js/widgets/item_look_fx.js#L263-L268) · [Room and target relighting](https://github.com/keyxmakerx/Chronicle/blob/17e62bd5d7fd215c98ca0361435a4a802f254c66/static/js/widgets/item_look_fx.js#L533-L569)

## A small renderer extension

1. Allow opt-in trusted art manifests to supply an alpha-preserving body image and shared normalized dimensions with named emitter and ground anchors. Move those anchors through the same transform as the item. The body image should fit the stage art bounds while retaining transparent apertures. Keep the existing token path for every unregistered image.
2. Add an explicit draw order for opt-in effects. Paint backdrop and ground receivers, rear motes, the item body, then front motes. For paths that enter a hollow item, register a foreground mask in the same image space. Paint the inside motes before that mask or remove their coverage with `destination-out` on a scratch canvas. Continue using `onTick` for UI updates.
3. Use the current ground plane at the item’s contact anchor. Keep a small, stable contact shadow, put the falloff and projected shadow onto the ground receiver only, and tint only the facing pixels of an optional item receiver mask. A monochrome mask with the same item transform is enough for a first version. One reusable scratch canvas per Stage is sufficient. Make the additional images optional, keep any RGB light map owner-tintable, avoid pixel readbacks each frame, and stop moving layers in Calm and Off.
4. Fit this into the existing look allowlists. Map asset IDs to local renderer-owned media and numeric metadata. Saved item looks can still choose a set of effects and tint values without providing executable drawing calls or a remote asset URL.

## Acceptance

- Place one mote behind a cage rib, in the gap beside it, and in open foreground. The rib hides the rear/inside mote, the gap passes it, and the front mote remains visible.
- Compare two positions of the same moving light. The lit edge changes sides and the shadow sits on the receiving worktop. The contact shadow stays under the item’s foot.
- With missing images or sidecars, the original item and its ordinary effects still load. With a changed tint, light and receiver agree on the color. With Calm, keep a still, soft highlight. With Off, leave the unlit art.
- Demonstrate the approach first on one alpha-preserving cage or open mount. The existing Chronicle Stage and existing reduced-motion system remain the integration targets.
