# WebXR Viewer

A lightweight Three.js desktop and Quest 1 test viewer for prepared GLB models.

## Running locally

Serve this directory rather than opening `index.html` as a file:

```bash
cd webvr/viewer
python3 -m http.server 8080
```

Open `http://localhost:8080/` for desktop testing. Quest 1 should use HTTPS or a trusted secure local-network deployment for immersive WebXR.

## Models and appearance

Place each prepared GLB in this directory. The static model list is `009.glb`, `058.glb`, `059.glb`, `122.glb`, `123.glb`, `138.glb`, and `139.glb`; `009.glb` remains the default.

Model `009.glb` loads the adjacent `009.appearance.json` carrier. It contains the supplied GULFDAY RGB6 palette and each source primitive's GLB triangle range and 16-bit source color word. Equal, nonzero bytes select an opaque palette color; unresolved, destination-dependent, and live-memory fills remain diagnostic. The palette colors are a preliminary visual improvement, not yet confirmed accurate.

Palette materials are opaque and front-sided by default. An optional boolean `two_sided` on an appearance primitive selects a DoubleSide variant for only that source range. Emit this field from the source primitive metadata; do not make every palette material DoubleSide as a workaround. The current checked-in sidecar does not yet include `two_sided`, so all its palette ranges retain the front-sided default. Diagnostic and normal-inspection materials remain DoubleSide.

The GLB contains the geometry and index buffer. Color instructions and source-to-triangle correspondence live in the sidecar metadata and are applied by the viewer at load time. Other listed models use a neutral diagnostic material until appearance data is prepared.

## Quest controls

- Right thumbstick: roll and pitch the displayed aircraft
- Left thumbstick: yaw and vertical movement; in model menu, push up/down to change selection
- A/X: reset pose
- B (right): toggle the help HUD
- Y (left): toggle grid
- Grip: open/close the model menu; trigger: load highlighted model
- Opening model menu shows the HUD and restores its previous visibility when closed
- Analog thumbsticks, triggers, and grip buttons provide variable input; HUD reports values
- Approximate render-loop FPS appears in the HUD

## Browser notes

- Meta Quest Browser is the confirmed test target
- Firefox Reality 2020 appeared stuck loading GLB
- Wolvic was tested and is currently considered unsuitable for this prototype

## Desktop controls

- Drag to orbit, scroll to zoom
- Select a model from the dropdown
- On-screen Normals, Wireframe, and Grid buttons; shortcuts `N`, `W`, `B`

## Rendering investigation

The GULFDAY result looks better in initial desktop/Quest viewing, but palette fidelity is unconfirmed. The helicopter has also appeared see-through from behind in both environments, with cockpit-cover colors visible inside. Palette materials use full opacity (`transparent: false` by default); Three.js front-face culling is a more plausible cause than alpha transparency. The existing diagnostic material is DoubleSide, which can hide a winding/culling issue when comparing against palette mode.

The appearance-group helper enforces continuous, non-overlapping triangle coverage and opts into DoubleSide only for ranges explicitly marked `two_sided`. `node --test appearance-ranges.test.mjs` tests the grouping policy and coverage guard without requiring a browser or local Three.js install. A real visual confirmation still needs the source metadata/GLB pair and desktop plus Quest testing; check source `two_sided` flags and GLB winding before expanding sidedness.
