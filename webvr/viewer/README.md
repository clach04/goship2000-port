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

The viewer reports the loaded mesh bounding box, source size, current scale, and whether WebXR is supported. Use the controls to inspect the model before changing the aircraft scale or coordinate orientation.

## Controls

- Desktop: drag to orbit, scroll to zoom
- Quest: enter the immersive session, then use the controller/trackpad or touch the controller ray against UI elements
- `N` toggles normal diagnostics
- `W` toggles wireframe
- `B` toggles the diagnostic grid

The runtime is intentionally simple and does not yet connect to GoShip simulation state.
