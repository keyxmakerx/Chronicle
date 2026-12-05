# Live geometry and light proof

The workbench now renders Ember Beacon and Moonwell Prism as real geometry. The source position, colour and power are live. Moving the source moves the light and cast shadows on the object and bench. The mote and its trail use normal scene depth testing, so the bars or shard can hide them. This proof uses WebGL2, a physically based point light, cube shadow maps, and a separate fixed studio light. Source size changes the core, halo and the shadow filter radius. It is a footprint and softness control for a point light, not a sampled area-light solver.

The model sources ship as GLB. Transparent PNG is the static item cutout. The fixed pre-rendered clip is only a fallback when graphics can’t start. The workbench is independent of Chronicle’s current 2D ItemLookFX.Stage.

For Chronicle, one option is an opt-in model sidecar per supported art asset with a trusted local model ID, default pose, and named sockets for the effect source and contact point. Keep existing 2D looks as the normal path elsewhere and for browsers without WebGL2. A smaller next engineering task is the rear/body/interior mask/front order proposed in `claude-layered-vfx.md`. That improves native 2D compositing without a second renderer.
