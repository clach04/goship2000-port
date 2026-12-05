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
- the aircraft is visible at the WebXR origin
- the first viewer has no Quest controller controls
- the model currently appears in the center of the starting view rather than at a separately positioned formation distance

The working browser should remain the primary Quest 1 test target. Browser compatibility should be recorded rather than assumed:

- **Meta Quest Browser:** immersive entry and head tracking confirmed
- **Firefox Reality 2020 build:** loads the page but appears to get stuck loading the GLB; no compatibility conclusion beyond this observed failure
- **Wolvic:** not yet tested; recheck the GLB loader, WebXR session entry, and Quest controller API support

## First milestone

1. Export or copy a single prepared GLB.
2. Load it in a desktop Three.js scene.
3. Establish native-to-WebXR coordinate and scale conversion.
4. Enter an immersive WebXR session on Quest 1. **Confirmed in the Meta Quest Browser.**
5. Verify that the model has recognizable size and orientation in both eyes.
6. Add a few live position updates.
7. Add Quest controller input and a vector HUD.

## Next milestone: controller input

The next implementation should add a Quest controller test before flight-simulation integration:

1. Place the aircraft in a comfortable position ahead of the player instead of directly at the starting origin.
2. Enumerate connected Quest controller sources and button/axis state.
3. Display a minimal controller-state readout or HUD in VR.
4. Prototype aircraft pitch, roll, yaw, throttle, fire, and camera/reset actions as viewer-side test state.
5. Map the tested inputs to a compact browser-to-Go simulation message protocol.
6. Keep Go responsible for flight state, collision, weapons, and authoritative poses.

This keeps headset tracking separate from aircraft control. Initially, turning the headset should change the XR view only; controller/thumbstick input should control the prototype aircraft or test camera.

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
