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

Immersive WebXR is confirmed working in the built-in Meta Quest Browser: Enter VR starts a session, the Apache is visible, turning the headset changes the view, and thumbstick aircraft test controls work. The controls affect only the local viewer model; they are not connected to GoShip simulation state.

## Quest controller test controls

The aircraft is placed six normalized viewer units ahead when entering VR, rather than at the headset origin. The in-VR help HUD reports controller hand, mapping, thumbstick axes, and each available gamepad button state. `T` means `GamepadButton.touched` (capacitive contact); `P` means actively pressed.

- Right thumbstick: roll and pitch the displayed aircraft
- Left thumbstick: yaw and move vertically (collective test)
- A/X: reset the displayed aircraft pose
- B/Y: toggle the in-VR help HUD on and off
- Triggers and grips: reported in the HUD; not otherwise assigned
- Headset: view only; it does not steer the aircraft
- Meta/Oculus and left Menu system buttons: not reported as usable gamepad controls in the tested Meta Quest Browser session; these appear system-reserved

Test observation: grip buttons report touched at the same time as pressed, without a separate resting-thumb touch state. This is recorded as observed behavior on the tested Quest/browser combination, not a WebXR guarantee.

The controller state is read from WebXR input sources and gamepads. The HUD uses the browser-provided mapping and raw button/axis values; physical controller capabilities and indices can vary by browser. Aircraft movement and normalized model scale are diagnostics, not a confirmed real-world scale or flight model. Go remains the intended authority for actual simulation state.

## Browser notes

- **Meta Quest Browser:** recommended current test target; immersive session entry, head tracking, and thumbstick controls are confirmed
- **Firefox Reality:** a 2020 build reached the page but appeared to get stuck loading `009.glb`; not a current supported target
- **Wolvic:** tested by the project owner and currently appears to be a lost cause for this prototype. Further debugging is not planned unless new evidence or a specific reproducible failure points to a fix

## Desktop controls

- Drag to orbit, scroll to zoom
- Click the on-screen Normals, Wireframe, and Grid buttons, or use `N`, `W`, and `B`
- `N` shows a normal-color diagnostic material; `W` toggles wireframe; `B` toggles the grid
