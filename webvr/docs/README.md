# WebXR Quest 1 Planning

## Goal

Create a stereoscopic native-3D WebXR flight experience for Meta Quest 1. The Go-side simulation remains authoritative; the browser/Quest side owns XR rendering, controls, meshes, and presentation.

## Appearance pipeline

Model 009's GULFDAY palette looked like a preliminary improvement, but palette results have not been confirmed accurate. The front/rear visibility issue was resolved in the viewer with opaque `DoubleSide` palette materials.

Private source data and generated runtime assets are not to be committed. The tracked `webvr/viewer/009.appearance.json` is slated for deletion; the viewer now expects all model mappings and palettes under ignored `webvr/viewer/local/` and defaults to Neutral when they are absent.

`webvr/extract_viewer_appearance.py` reads a local prepared directory's `world/index.json`, extracts source primitive triangle ranges and inherited `two_sided` metadata for models 009, 058, 059, 122, 123, 138, and 139, and exports RGB6 palettes to the ignored local runtime directory. The viewer combines one model mapping with any selected palette so time-of-day palettes do not need duplicate per-model sidecars. It checks full, non-overlapping triangle coverage.

## Testing / next steps

1. Run the extractor against locally prepared assets and inspect its coverage validation.
2. Copy the seven corresponding GLBs to `webvr/viewer/`; all are ignored locally.
3. Run the viewer and verify colors work on desktop, then test model/palette selection and Quest grip controls.
4. Capture which available palettes represent the desired times of day; do not assume palette naming until verified from local data.
5. Keep palette fidelity marked preliminary pending visual comparison.
