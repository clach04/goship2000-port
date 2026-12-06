# WebXR Quest 1 Planning

## Goal

Create a stereoscopic native-3D WebXR flight experience for Meta Quest 1.

V1 uses GPU geometry in WebGL2 rather than reproducing the existing CPU-rendered 320×200 presentation. The initial visual direction is solid or lightly shaded geometry, no cockpit or textures, a small vector HUD, and headset tracking that does not steer the aircraft simulation.

The Go-side flight simulation remains authoritative. The browser/Quest side owns the XR session, headset poses, per-eye cameras, input, GPU resources, meshes, and presentation state.

## Technology and assets

Use Three.js for the initial prototype: WebGL2, WebXR immersive sessions, GLB loading, simple materials, and desktop testing before Quest. WebGPU is not a V1 target; vanilla WebGL2 remains a fallback if Three.js proves unsuitable.

V1 consumes offline-prepared assets, not original DAT/CAT installations or `.g2pak` runtime files:

```text
original game installation
  -> GoShip loose asset preparation
  -> Python inventory/export tools
  -> Quest-ready geometry and manifest
  -> WebXR browser loads assets once
```

## Runtime data flow

```text
Go simulation -> presentation state -> JavaScript -> Three.js GPU scene
```

Updates may include player/camera pose, model ID, entity transforms/status, animation, effects, and HUD values. The browser should not receive or rasterize a final desktop frame.

## Current Quest 1 progress

The GLB viewer works in the built-in Meta Quest Browser: immersive entry, headset tracking, thumbstick aircraft test controls, and a head-locked help view are confirmed. The model is placed ahead of the starting viewpoint and normalized for viewing; scale is not yet a real-world claim.

The viewer now supports a static model list: `009.glb` (default), `058.glb`, `059.glb`, `122.glb`, `123.glb`, `138.glb`, and `139.glb`. Desktop users choose from a dropdown. In VR, grip opens/closes a head-locked model menu, the left thumbstick changes the selection, and a trigger loads it. This avoids requiring visible hands or a controller ray in this initial menu.

Controller controls remain local viewer tests:

- Right thumbstick: roll/pitch; left thumbstick: yaw/vertical movement
- A/X: reset pose
- B on right: toggle help view; Y on left: toggle grid
- Grip/squeeze: toggle model menu; trigger: select current model
- Analog thumbsticks, triggers, and grip buttons provide analog/variable input; the HUD reports values and pressed/touched state
- Meta/Oculus and left Menu system buttons were not exposed as app controls in the tested Quest Browser
- Grip touch was reported only during press in the tested setup

Browser observations: Meta Quest Browser successfully entered XR and loaded the model. Firefox Reality 2020 appeared stuck loading GLB. Wolvic was tested and is currently considered unsuitable for this prototype. These are observed results, not universal browser compatibility claims.

## Next milestone

Connect tested controller input to a compact browser-to-Go presentation/control protocol. Go remains authoritative for flight state, collision, weapons, and poses. Headset tracking remains view-only.

## Quest 1 constraints and visual scope

Prefer low-poly geometry, few draw calls, retained GPU buffers, instancing, solid shaders, and no PBR, dynamic shadows, texture sampling, or post-processing initially. Candidate visuals include flat-shaded polygons, solid/vertex colors, basic lighting, silhouette/team colors, simple fog, line/point effects, and vector HUD. Defer legacy checkerboard behavior, terrain occlusion rules, cockpit instruments, texture atlases, and pixel-perfect reproduction.

## Future desktop use

Keep the renderer behind a scene-description interface so a later native desktop/OpenXR backend can consume the same poses and exported meshes without rewriting simulation or browser prototype.
