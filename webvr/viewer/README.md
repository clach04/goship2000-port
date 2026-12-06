# WebXR Viewer

A lightweight Three.js desktop and Quest 1 test viewer for prepared GLB models.

## Running locally

Serve `webvr/viewer` over HTTP rather than opening `index.html` directly:

```bash
cd webvr/viewer
python3 -m http.server 8080
```

Open `http://localhost:8080/` for desktop testing. Quest Browser requires HTTPS or a trusted secure local-network setup for immersive WebXR.

## Local-only model and palette preparation

The viewer needs prepared GLBs plus model range mappings and palette data. None of those generated assets belong in Git. From the repository root, run:

```bash
python3 webvr/extract_viewer_appearance.py /path/to/your/loose-prepared-assets
```

The input must contain `world/index.json` and each referenced GLB under `world/`. By default the extractor writes `webvr/viewer/local/appearance-manifest.json`, one model mapping per supported model, and palette files. It validates that the source `glb_triangle_range` values cover each GLB triangle exactly once and carries source `two_sided` metadata forward. Add `--force` only when intentionally regenerating those private outputs.

Copy the seven prepared GLBs (`009`, `058`, `059`, `122`, `123`, `138`, and `139`) into `webvr/viewer/`. Both `/webvr/viewer/local/` and viewer-level `*.glb` files are ignored by Git. Never commit original game data or derived private palette/mapping data.

The viewer starts in Neutral if local outputs are absent. A palette changes only color lookup; model-specific triangle mappings are shared across palette choices. Unsupported or absent palettes fall back to Neutral and report an error in the status panel.

## Controls

Desktop: drag to orbit, wheel to zoom, select Model and Palette from their dropdowns. Normals/Wireframe/Grid buttons and `N`, `W`, `B` shortcuts remain available.

Quest: right thumbstick rolls/pitches, left thumbstick yaws/moves vertically, A/X resets, B toggles help, Y toggles grid. Left grip opens the model menu; right grip opens the palette menu. Use the corresponding stick to navigate and that controller's trigger to load/apply.

Palette assignments are preliminary visual tests, not confirmed color-accuracy claims.
