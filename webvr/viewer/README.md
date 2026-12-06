# WebXR Viewer

A lightweight Three.js desktop and Quest 1 test viewer for prepared GLB models.

## Running locally

Serve this directory, rather than opening `index.html` as a file:

```bash
cd webvr/viewer
python3 -m http.server 8080
```

Open `http://localhost:8080/` for desktop testing. Quest 1 should use the same server over HTTPS or a trusted local-network deployment because WebXR immersive mode requires a secure context.

## Models

Place each prepared model GLB in this directory. The static model list is `009.glb`, `058.glb`, `059.glb`, `122.glb`, `123.glb`, `138.glb`, and `139.glb`; `009.glb` is the default. These assets are intentionally not committed. Do not add original DAT/CAT data or unlicensed exports to the repository.

The viewer normalizes each source model to a four-unit maximum extent for inspection; source GLB units are not assumed to be metres.

## Quest 1 test status

Immersive WebXR is confirmed working in the built-in Meta Quest Browser: Enter VR starts a session, the model is visible ahead of the starting viewpoint, headset turning changes the view, and thumbstick aircraft test controls work. These controls affect only the local viewer model, not GoShip simulation state.

## Quest controller controls

- Right thumbstick: roll and pitch the displayed aircraft
- Left thumbstick: yaw and move vertically (collective test); in the model menu, push up/down to move the selection up/down
- A/X: reset the displayed aircraft pose
- B (right controller): toggle the in-VR help view
- Y (left controller): toggle the scene grid
- Grip/squeeze: open or close the in-VR model menu; trigger: load the highlighted model
- Opening the model menu temporarily shows the help HUD even if help was hidden; closing the menu restores the previous help visibility
- The head-locked menu needs no visible hands or controller ray
- Analog thumbsticks, triggers, and grip buttons provide analog/variable input; the HUD reports button pressed/touched flags and analog values
- Headset: view only; it does not steer the aircraft
- System Meta/Oculus and left Menu buttons: not exposed as app controls in the tested Meta Quest Browser

The menu contains the static model list above. The default remains `009.glb`. Keep the menu open while loading to see progress or errors; successful loads close the menu, while failures leave the previous model available.

The HUD also shows an approximate render-loop FPS, updated twice per second. It is a useful first-pass signal for stutters or performance changes during model swaps, but it is not a GPU timing measurement or a full frame-time analysis.

The viewer uses the browser-provided WebXR gamepad mapping. Grip touch was reported only while pressed in the tested setup. Aircraft movement and normalized model scale are diagnostics, not a confirmed real-world scale or flight model.

## Browser notes

- **Meta Quest Browser:** recommended test target; immersive session entry, head tracking, and thumbstick controls confirmed
- **Firefox Reality:** a 2020 build reached the page but appeared to get stuck loading GLB; not a current supported target
- **Wolvic:** tested by the project owner and considered unsuitable for this prototype at present

## Desktop controls

- Drag to orbit, scroll to zoom
- Choose a GLB from the Model list
- Click the on-screen Normals, Wireframe, and Grid buttons, or use `N`, `W`, and `B`
- `N` shows a normal-color diagnostic material; `W` toggles wireframe; `B` toggles the grid
