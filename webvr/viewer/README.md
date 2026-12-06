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

Model `009.glb` loads the adjacent `009.appearance.json` carrier. It contains the supplied GULFDAY RGB6 palette and each source primitive's GLB triangle range and 16-bit source color word. Equal, nonzero color bytes map to that palette index; zero-color faces are shown in the diagnostic material because their source fill is destination-dependent. This is a useful palette-backed visual test, not a claim that every source rendering effect is reconstructed.

The GLB contains the geometry and index buffer. Color instructions and source-to-triangle correspondence live in the sidecar metadata and are applied by the viewer at load time. Other listed models currently use the neutral diagnostic material until their sidecars are prepared.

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
