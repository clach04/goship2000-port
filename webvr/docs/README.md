# WebXR Quest 1 Planning

## Goal

Create a stereoscopic native-3D WebXR flight experience for Meta Quest 1.

V1 uses GPU geometry in WebGL2 rather than reproducing the existing CPU-rendered 320×200 presentation. It deliberately uses a simpler visual style:

- solid-color or lightly shaded 3D geometry
- no surface textures
- no cockpit model
- no legacy pixel-frame presentation
- a small vector-style stereo HUD
- WebXR head tracking without making headset look control the aircraft simulation

The Go-side flight simulation remains authoritative. The browser/Quest side owns the XR session, headset poses, per-eye cameras, input, GPU resources, meshes, and presentation state.

## Technology direction

Use Three.js for the WebXR prototype:

- WebGL2 rendering
- WebXR immersive-session support
- GLB loading
- simple solid materials
- desktop browser testing before Quest deployment

Vanilla WebGL2 remains a fallback if Three.js proves unsuitable for Quest 1 performance or compatibility. WebGPU is not a target.

## Asset pipeline

V1 consumes an offline-exported asset package, not the original DAT/CAT installation or `.g2pak` runtime files:

```text
original game installation
  -> GoShip loose asset preparation
  -> Python inventory/export tools
  -> Quest-ready geometry and manifest
  -> WebXR browser loads assets once
```

The prepared world bundle exports model geometry as GLB plus sidecar primitive metadata more detailed than an ordinary GLB material. See `webvr/docs/aircraft-models.md` for the confirmed aircraft-to-model mapping (009, 058, 059, 122, 123, 138, 139 — with 139 shared by both Comanche gunship and scout variants).

## Appearance pipeline

Private prepared assets and generated appearance files must remain outside Git. `webvr/extract_viewer_appearance.py` reads prepared `world/index.json` (including Go JSON field casing and base64 `[]byte` palettes), extracts model triangle mappings and local RGB6 palettes, validates full triangle coverage, and writes ignored files under `webvr/viewer/local/`.

Each generated palette file combines its RGB6 table with the model mapping table; the viewer selects the active model's ranges and applies that palette. Failed appearance loads leave the neutral/prior model visible and report the failure rather than hiding the aircraft.

Model 009's see-through issue was resolved with opaque `DoubleSide` palette materials. Palette colors are preliminary visual tests, not confirmed accurate.

Historical notes (resolved but worth keeping):

- Appearance carriers map each source primitive's `glb_triangle_range` to an interpreted material: equal 16-bit bytes (e.g. `0x6868`) map the low byte through the time-of-day palette; unresolved, destination-match, and live-memory fill words remain diagnostic, not a canonical source recolor.
- Triangle coverage is guarded at load time: ranges must start at triangle zero, be contiguous without overlap, and cover the full GLB index-buffer triangle count (009: 74 ranges over 128 triangles). An optional boolean `two_sided` per appearance primitive selects `DoubleSide` for only that range; source `TwoSided` group flags should be joined from source metadata when regenerating, not inferred visually.
- Regression tests: `cd webvr/viewer && node --test appearance-ranges.test.mjs`.

## Runtime data flow

The browser receives compact presentation updates:

```text
Go simulation -> presentation state -> JavaScript -> Three.js GPU scene
```

Updates may include player/camera pose, model ID, entity transforms/status, animation, effects, and HUD values. The browser should not receive or rasterize a final desktop frame.

## Current Quest 1 progress

The GLB viewer works in the built-in Meta Quest Browser: immersive entry, headset tracking, thumbstick aircraft test controls, and a head-locked help view are confirmed. The model is placed ahead of the starting viewpoint and normalized for viewing; scale is not yet a real-world claim.

Controller controls remain local viewer tests:

- Right thumbstick: roll/pitch; left thumbstick: yaw/vertical movement
- A/X: reset pose
- B on right: toggle help view; Y on left: toggle grid
- Grip/squeeze: toggle model menu; trigger: select current model
- Analog thumbsticks, triggers, and grip buttons provide analog/variable input; the HUD reports values and pressed/touched state
- Meta/Oculus and left Menu system buttons were not exposed as app controls in the tested Quest Browser
- Grip touch was reported only during press in the tested setup

VR model menu: the viewer supports a static model list (`009.glb` default, plus `058`, `059`, `122`, `123`, `138`, `139`). Desktop users choose from a dropdown. In VR, grip opens/closes a head-locked model menu, the left thumbstick changes selection, and a trigger loads it — no visible hands or controller ray needed.

Browser observations (recorded from testing, not universal compatibility claims):

- **Meta Quest Browser:** immersive entry, head tracking, and controller thumbstick input confirmed
- **Firefox Reality 2020 build:** page reached, but GLB loading appeared stuck
- **Wolvic:** tested by the project owner; currently considered unsuitable for this prototype

Controller and desktop plan:

- Desktop: independent Model and Palette dropdowns.
- Quest: left grip opens model selection; right grip opens palette selection.
- The right and left thumbsticks navigate their respective menus.
- Trigger loads a model or applies a palette.
- Other controller bindings remain unchanged.

## First milestone

1. Export or copy a single prepared GLB. **Done.**
2. Load it in a desktop Three.js scene. **Done.**
3. Establish native-to-WebXR coordinate and scale conversion. **Done (normalized for viewing).**
4. Enter an immersive WebXR session on Quest 1. **Confirmed in the Meta Quest Browser.**
5. Verify that the model has recognizable size and orientation in both eyes. **Done.**
6. Add a few live position updates. — *not yet*
7. Add Quest controller input and a vector HUD. **Basic local viewer controls and a toggleable help HUD are working.**

## Next milestone

1. Regenerate local files with `--force` and copy prepared GLBs into the viewer folder.
2. Verify colors on desktop and Quest across each model and available palette.
3. Connect the tested controller input to a compact browser-to-Go presentation/control message protocol. Keep Go authoritative for flight state, collision, weapons, and poses. Headset tracking remains a view-only input; it should not steer the aircraft simulation.

## Quest 1 constraints

Keep the prototype conservative:

- low-poly exported models
- one or few draw calls per model family
- retained GPU buffers
- instancing where appropriate
- solid shaders
- no PBR
- no dynamic shadow maps initially
- no texture sampling in core V1
- no full-screen post-processing
- no textures or cockpit geometry

Geometry and scale should be verified on-device rather than assumed from desktop rendering.

## Visual scope

V1 may use:

- flat-shaded polygons
- solid face or vertex colors
- basic directional lighting
- clear silhouette and team colors
- simple fog or atmospheric bands
- line/point effects
- vector HUD elements

V1 should not initially attempt:

- legacy checkerboard field behavior
- source-specific terrain occlusion rules
- cockpit instrumentation
- texture atlases
- original pixel-perfect presentation
- PBR materials

## Future desktop use

Keep the renderer behind a scene-description interface. That should allow a later native desktop/OpenXR backend to consume the same poses and exported meshes without rewriting the simulation or browser prototype.
