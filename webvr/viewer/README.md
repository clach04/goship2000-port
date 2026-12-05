# WebXR Viewer

A lightweight Three.js desktop and Quest 1 test viewer for prepared GLB models.

## Running locally

Serve this directory, rather than opening `index.html` as a file:

```bash
cd webvr/viewer
python3 -m http.server 8080
```

Open `http://localhost:8080/` for desktop testing. Quest 1 should use the same server over HTTPS or a trusted local-network deployment because WebXR immersive mode requires a secure context.

## Apache test model

Place the prepared Apache GLB in this directory with the exact name:

```text
009.glb
```

That file is intentionally not committed. Do not add original DAT/CAT data or unlicensed exports to the repository.

The viewer reports the source bounding-box dimensions and normalizes the model to a four-unit extent for easier inspection. Source GLB units are not assumed to be metres. Use the controls to inspect geometry and orientation before deciding on a world scale.

## Quest 1 test status

Immersive WebXR is confirmed working in the built-in Meta Quest Browser:

- Enter VR starts the immersive session
- the Apache GLB is visible
- turning the headset changes the view
- Quest controller input is not implemented yet
- the model is visible at the XR starting origin, in the center of the initial view

There are no in-VR diagnostic buttons or Quest controls in the current viewer. The desktop Normal, Wireframe, and Grid controls are ordinary webpage controls and are not the in-VR input system.

## Browser notes

- **Meta Quest Browser:** recommended current test target; immersive session entry and headset tracking are confirmed
- **Firefox Reality:** a 2020 build is usable for some XR history but is not a current supported target. It reaches the page but can get stuck loading `009.glb`; no fix is currently assumed
- **Wolvic:** pending test. Check HTTPS/WebXR support, GLB loading, the Three.js module imports, and Quest controller/gamepad state

## Controls

- Desktop: drag to orbit, scroll to zoom
- Click the on-screen Normals, Wireframe, and Grid buttons, or use `N`, `W`, and `B`
- `N` shows a normal-color diagnostic material
- `W` toggles wireframe
- `B` toggles the diagnostic grid

The next implementation milestone is Quest controller input. It should first test thumbstick and button state, place the aircraft at a comfortable position ahead of the starting headset pose, and provide a VR-visible test readout before the viewer connects to GoShip simulation state.
