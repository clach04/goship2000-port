# WebXR Viewer

A lightweight Three.js desktop and Quest 1 test viewer for prepared GLB models.

## Running locally

Serve this directory rather than opening `index.html` as a file:

```bash
cd webvr/viewer
python3 -m http.server 8080
```

Open `http://localhost:8080/` for desktop testing. Quest 1 should use HTTPS or a trusted secure local-network deployment for immersive WebXR.

## Private appearance data

Prepared appearance files are runtime-only and must not be committed. Place private data under:

```text
webvr/viewer/local/
  appearance-manifest.json
  009-gulfsomething.json
```

The manifest is an optional, local-only JSON object:

```json
{
  "palettes": [
    { "name": "GULFDAY", "file": "009-gulfsomething.json" }
  ]
}
```

Each palette file must describe one model and contain the local private RGB6 palette plus GLB triangle ranges. The repository contains no source names or values beyond the local operator's private prepared files:

```json
{
  "model": "009",
  "palette": "GULFDAY",
  "palette_rgb6_base64": "...768 RGB6 bytes as base64...",
  "primitives": [
    { "triangle_start": 0, "triangle_count": 1, "source_colour": 26728 }
  ]
}
```

No tracked `.glb`, `*.appearance.json`, or `local/` runtime file is required to build or test source code. The viewer starts on Neutral and catches missing or invalid private appearance data with a neutral fallback. Palette accuracy is preliminary until visually confirmed from privately prepared source data.

## Desktop controls

- Drag to orbit, scroll to zoom
- Select a model from the dropdown
- Select a private palette from the Palette dropdown
- Normals, Wireframe, and Grid diagnostic controls
- Shortcuts `N`, `W`, `B`

## Quest controls

- Right thumbstick: roll and pitch
- Left thumbstick: yaw and vertical movement
- A/X: reset pose
- B: toggle the help HUD
- Y: toggle grid
- Left grip: open/close model menu
- Right grip: open/close palette menu
- Trigger: load selected model or apply selected palette
- Left thumbstick navigates model menu; right thumbstick navigates palette menu

## Browser notes

- Meta Quest Browser is the confirmed test target
- Palette and GLB runtime files require the viewer to be served, not opened via `file://`
- Firefox Reality 2020 appeared stuck loading GLB
- Wolvic was tested and is currently considered unsuitable for this prototype
