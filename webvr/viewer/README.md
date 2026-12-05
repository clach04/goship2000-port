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

Immersive WebXR is confirmed working in the built-in Meta Quest Browser: Enter VR starts a session, the Apache is visible, and turning the headset changes the view. Quest controller input is now polled through each WebXR input source's gamepad. The current controls are a local viewer prototype only; they do not control or update GoShip simulation state.

## Quest controller test controls

The aircraft is placed six normalized viewer units ahead when entering VR, rather than at the headset origin. The in-VR HUD reports controller hand, mapping, thumbstick axes, and each button's state. `T` means `GamepadButton.touched` (capacitive contact); `P` means actively pressed. This allows checking whether the Quest Touch controller reports a resting thumb on a control separately from a press.

- Right thumbstick: roll and pitch the displayed aircraft
- Left thumbstick: yaw and move vertically (collective test)
- A/X: reset the displayed aircraft pose
- B/Y: toggle the grid
- Triggers and grips: reported in the HUD; not yet assigned an action
- Headset: view only; it does not steer the aircraft

The input code uses the WebXR gamepad `xr-standard` layout when available and exposes raw button/axis values in the HUD so browser/controller differences can be seen during testing. The viewer's normalized model scale and aircraft movement are diagnostics, not a confirmed real-world scale or flight model. Go remains the intended authority for actual simulation state.

## Browser notes

- **Meta Quest Browser:** recommended current test target; immersive session entry and headset tracking are confirmed
- **Firefox Reality:** a 2020 build reached the page but appeared to get stuck loading `009.glb`; this observation is not a general compatibility conclusion
- **Wolvic:** pending test. Check HTTPS/WebXR support, GLB loading, Three.js module imports, and controller gamepad/touch state

## Desktop controls

- Drag to orbit, scroll to zoom
- Click the on-screen Normals, Wireframe, and Grid buttons, or use `N`, `W`, and `B`
- `N` shows a normal-color diagnostic material; `W` toggles wireframe; `B` toggles the grid
