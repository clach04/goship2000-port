# WebXR Viewer

A lightweight Three.js desktop and Quest 1 test viewer for prepared GLB models.

## Running locally

Serve this directory, rather than opening `index.html` as a file:

```bash
cd webvr/viewer
python3 -m http.server 8080
```

Open `http://localhost:8080/` for desktop testing. Quest 1 should use the same server over HTTPS or a trusted local-network deployment because WebXR immersive mode requires a secure context.

## Models and appearance

Place the prepared model GLBs in this directory. The static model list is `009.glb`, `058.glb`, `059.glb`, `122.glb`, `123.glb`, `138.glb`, and `139.glb`; `009.glb` remains the default.

V1 initially applies a source-indexed diagnostic appearance to model `009.glb` using the prepared `GULFDAY` palette. Equal-byte primitive words such as `0x6868` use the low byte as a palette index. Special or unresolved words remain diagnostic colors rather than being guessed.

The sidecar-to-GLB primitive mapping is kept in the viewer package as a generated JSON file, rather than embedded into the GLB geometry. This is intentional: the prepared GLB stores vertices and triangle indices, while source `colour`, `opcode`, and `glb_triangle_range` metadata remain in `world/index.json`.

Palette changes are not yet connected to simulation state. `GULFDAY` is the first visual test palette; `EURODAY` can be added as a preset after the 009 mapping is validated.

## Quest 1 test status

Immersive WebXR is confirmed working in the built-in Meta Quest Browser. Model loading, head tracking, thumbstick movement, grip-opened model menu, in-VR FPS, and the help/grid controls are implemented.

## Quest controller controls

- Right thumbstick: roll and pitch the displayed aircraft
- Left thumbstick: yaw and move vertically (collective test); in the model menu, push up/down to change the selection
- A/X: reset the displayed aircraft pose
- B (right controller): toggle the in-VR help view
- Y (left controller): toggle the scene grid
- Grip/squeeze: open or close the in-VR model menu; trigger: load the highlighted model
- Opening the model menu temporarily shows the help HUD and restores the previous help state on close
- Analog thumbsticks, triggers, and grip buttons provide variable input
- The HUD reports button pressed/touched state and analog values

## Desktop controls

- Drag to orbit, scroll to zoom
- Choose a GLB from the Model list
- Click Normals, Wireframe, or Grid, or use `N`, `W`, and `B`
- `N` toggles normal-color diagnostics; `W` toggles wireframe; `B` toggles the grid
