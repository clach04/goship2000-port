# WebXR Quest 1 Planning

## Goal

Create a stereoscopic native-3D WebXR flight experience for Meta Quest 1.

V1 will render GPU geometry in WebGL2 rather than reproduce the existing CPU-rendered 320×200 presentation. It will deliberately use a simpler visual style:

- solid-color or lightly shaded 3D geometry
- no surface textures
- no cockpit model
- no legacy pixel-frame presentation
- a small vector-style stereo HUD
- WebXR head tracking without making headset look control the aircraft simulation

The Go-side flight simulation should remain authoritative. The browser/Quest side owns the XR session, headset poses, per-eye cameras, input, GPU resources, meshes, and presentation state.

## Technology direction

Use Three.js for the initial WebXR prototype:

- WebGL2 rendering
- WebXR immersive-session support
- GLB loading
- simple solid materials
- instanced or individually positioned models
- desktop browser testing before Quest deployment

Vanilla WebGL2 remains an option if Three.js proves unsuitable for Quest 1 performance or compatibility.

WebGPU is not a target for V1.

## Asset pipeline

V1 should consume an offline-exported asset package, not the original DAT/CAT installation or `.g2pak` runtime files.

```text
original game installation
  -> GoShip loose asset preparation
  -> Python inventory/export tools
  -> Quest-ready geometry and manifest
  -> WebXR browser loads assets once
```

The prepared world bundle already exports model geometry as GLB. It also contains source primitive and model metadata that is more detailed than an ordinary GLB material. V1 initially needs the vertex and triangle geometry, plus its own simple model colors.

## Runtime data flow

The browser should receive compact presentation updates:

```text
Go simulation -> presentation state -> JavaScript -> Three.js GPU scene
```

Each frame may include:

- player and camera pose
- aircraft or vehicle model ID
- world position and orientation
- entity/team status
- animation state
- projectile and effect state
- HUD values

The browser should not receive or rasterize a final desktop frame.

## Current Quest 1 progress

The Apache GLB viewer has passed an immersive WebXR test in the built-in Meta Quest browser:

- the desktop browser renders the normalized Apache model and diagnostics
- Enter VR starts an immersive session
- headset view changes when the user turns
- the aircraft is visible ahead of the starting viewpoint
- Quest thumbstick controls affect the displayed aircraft in the local viewer prototype
- the in-VR HUD reports gamepad button `pressed` and `touched` states where the browser provides them
- the A/X face buttons reset the aircraft and B/Y toggle the help HUD
- the Meta/Oculus and left Menu system buttons were not exposed as usable gamepad controls in the tested Quest Browser session
- grip buttons reported `touched` only while pressed in the tested setup

Browser compatibility is based on testing, not assumed:

- **Meta Quest Browser:** immersive entry, head tracking, and controller thumbstick input confirmed
- **Firefox Reality 2020 build:** page reached, but GLB loading appeared stuck
- **Wolvic:** tested by the project owner; currently considered unsuitable for this prototype, with no further investigation planned unless a specific reproducible issue emerges

## First milestone

1. Export or copy a single prepared GLB.
2. Load it in a desktop Three.js scene.
3. Establish native-to-WebXR coordinate and scale conversion.
4. Enter an immersive WebXR session on Quest 1. **Confirmed in the Meta Quest Browser.**
5. Verify that the model has recognizable size and orientation in both eyes.
6. Add a few live position updates.
7. Add Quest controller input and a vector HUD. **Basic local viewer controls and a toggleable help HUD are working.**

## Next milestone

Connect the tested controller input to a compact browser-to-Go presentation/control message protocol. Keep Go authoritative for flight state, collision, weapons, and poses. Headset tracking remains a view-only input; it should not steer the aircraft simulation.

## Quest 1 constraints

Keep the first prototype conservative:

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
